package main

import (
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
		logError(err, "main", sentry.LevelError, nil)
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
		logError(error, "getUser", sentry.LevelError, nil)
		http.Error(w, "An error occurred", http.StatusInternalServerError)
	})
	r.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		users, err := getUser(db)
		if err != nil {
			logError(err, "getUser error", sentry.LevelError, nil)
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

func getUser(db *sql.DB) (users []User, err error) {
	rows, err := db.Query("SELECT * FROM users")
	if err != nil {
		logError(err, "getUser", sentry.LevelError, nil)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name string
		err = rows.Scan(&id, &name)
		if err != nil {
			logError(err, "getUser", sentry.LevelError, nil)
			return
		}
		users = append(users, User{ID: id, Name: name})
	}
	if err = rows.Err(); err != nil {
		logError(err, "getUser", sentry.LevelError, nil)
		return
	}
	return users, nil
}

func logError(err error, tag string, level sentry.Level, extra any) {
	slog.Info("Logging error to Sentry", "error", err)
	if logMode == "sentry" {
		sentry.WithScope(func(scope *sentry.Scope) {
			scope.SetLevel(level)
			scope.SetTag("tag", tag)
			if extra != nil {
				scope.SetExtra("error", extra)
			}
			sentry.CaptureMessage(err.Error())
			sentry.CaptureException(err)
		})
	} else {
		day := time.Now().Format("2006-01-02")
		var file *os.File
		var err error
		//check file exists
		_, err = os.Stat(day + ".log")
		if os.IsNotExist(err) {
			//create file
			file, err = os.Create(day + ".log")
			if err != nil {
				slog.Info("Failed to create log file", "error", err)
			}
		} else if err != nil {
			slog.Info("Failed to check log file", "error", err)
		} else {
			//open file
			file, err = os.OpenFile(day+".log", os.O_APPEND|os.O_WRONLY, 0644)
			if err != nil {
				slog.Info("Failed to open log file", "error", err)
			}
		}
		defer file.Close()
		logger := slog.New(slog.NewJSONHandler(file, nil))
		logger.Error("Error occurred",
			"error", err,
			"tag", tag,
			"level", level,
			"extra", extra,
		)
	}
}
