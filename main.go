package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	_ "github.com/lib/pq" // PostgreSQL driver
)

var logMode string

func main() {

	ctx := context.TODO()

	sentryDSN, ok := os.LookupEnv("SENTRY_DSN")
	if ok {
		logMode = "sentry"
		err := sentry.Init(sentry.ClientOptions{
			Dsn:              sentryDSN,
			Debug:            true, //conditional debug logging
			TracesSampleRate: 0.2,  // Adjust the sample rate as needed
			SendDefaultPII:   true,
		})
		if err != nil {
			slog.Info("Failed to initialize Sentry", "error", err)
		}
		defer sentry.Flush(2 * time.Second) // Flush buffered events before the program terminates
	} else {
		logMode = "stdout"
	}

	db, err := sql.Open("postgres", "user=postgres password=yourpassword dbname=yourdb sslmode=disable")
	if err != nil {
		logError(err, "failed to connect to database", "database", sentry.LevelError, nil)
		return
	}
	defer db.Close()

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Hello World!"))
	})

	r.Get("/error", func(w http.ResponseWriter, r *http.Request) {
		error := errors.New("An error occurred")
		logError(error, "test error", "error", sentry.LevelError, nil)
		http.Error(w, "An error occurred", http.StatusInternalServerError)
	})
	r.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		users, err := getUser(db, ctx)
		if err != nil {
			w.Write([]byte("Failed to get users"))
			return
		}
		usersJSON, _ := json.Marshal(users)
		w.Write([]byte("Users: " + string(usersJSON)))
	})
	http.ListenAndServe(":3000", r)
	slog.Info("Server started on http://localhost:3000")

}

type User struct {
	ID   int
	Name string
}

func getUser(db *sql.DB, ctx context.Context) (users []User, err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		logError(err, "failed to get connection", "getUser", sentry.LevelError, nil)
		return
	}
	rows, err := conn.QueryContext(ctx, "SELECT * FROM users")
	if err != nil {
		logError(err, "failed to query", "getUser", sentry.LevelError, nil)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name string
		err = rows.Scan(&id, &name)
		if err != nil {
			logError(err, "failed to scan", "getUser", sentry.LevelError, nil)
			return
		}
		users = append(users, User{ID: id, Name: name})
	}
	if err = rows.Err(); err != nil {
		logError(err, "rows error", "getUser", sentry.LevelError, nil)
		return
	}
	return users, nil
}

func logError(err error, title, tag string, level sentry.Level, extra any) {
	// slog.Info("Logging error to Sentry", "error", err)
	if logMode == "sentry" {

		sentry.CaptureEvent(&sentry.Event{
			Message: title,
			Level:   level,
			Tags: map[string]string{
				"tag": tag,
			},
			Extra: map[string]interface{}{
				"extra": extra,
			},
			Exception: []sentry.Exception{
				{
					Type:   title,
					Value:  err.Error(),
					Module: tag,
				},
			},
		})
	} else {
		day := time.Now().Format("2006-01-02")
		var file *os.File
		var newErr error
		//check file exists
		_, newErr = os.Stat(day + ".log")
		if os.IsNotExist(newErr) {
			//create file
			file, newErr = os.Create(day + ".log")
			if newErr != nil {
				slog.Info("Failed to create log file", "error", newErr)
			}
		} else if newErr != nil {
			slog.Info("Failed to check log file", "error", newErr)
		} else {
			//open file
			file, newErr = os.OpenFile(day+".log", os.O_APPEND|os.O_WRONLY, 0644)
			if newErr != nil {
				slog.Info("Failed to open log file", "error", newErr)
			}
		}
		defer file.Close()
		logger := slog.New(slog.NewJSONHandler(file, nil))
		logger.Error(title,
			"error", err,
			"tag", tag,
			"level", level,
			"extra", extra,
		)
	}
}
