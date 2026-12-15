# go-backend

פרויקט למידה ל-Go ול-Backend: REST API לניהול משימות, עם Postgres (מקומי או Supabase), שרץ על Cloud Run של GCP.

## מבנה

```
cmd/api/            נקודת הכניסה: config, חיבור DB, migrations, שרת HTTP, graceful shutdown
internal/config/    טעינת הגדרות ממשתני סביבה
internal/database/  pool של pgx והרצת migrations (goose)
internal/task/      מודל Task ו-Store מול Postgres
internal/httpapi/   handlers, ניתוב (net/http), middleware ובדיקות
migrations/         קבצי SQL, מוטמעים בבינארי עם go:embed
```

## הרצה מקומית

דרישות: Go 1.26 ומעלה ו-Docker.

```bash
cp .env.example .env
make db      # מפעיל Postgres בדוקר
make run     # מריץ את ה-API על פורט 8080
```

או הכל בדוקר: `make up`.

## API

| Method | Path          | Body                     |
|--------|---------------|--------------------------|
| GET    | /healthz      |                          |
| GET    | /tasks        |                          |
| POST   | /tasks        | `{"title": "..."}`       |
| GET    | /tasks/{id}   |                          |
| PATCH  | /tasks/{id}   | `{"done": true}`         |
| DELETE | /tasks/{id}   |                          |

```bash
curl -X POST localhost:8080/tasks -d '{"title":"ללמוד Go"}'
```

## חיבור ל-Supabase

1. יוצרים פרויקט ב-supabase.com.
2. בלשונית Connect מעתיקים את ה-connection string של **Transaction pooler** (פורט 6543).
3. ב-`.env` מגדירים `DATABASE_URL` עם הכתובת הזו, ו-`DB_SIMPLE_PROTOCOL=true`, כי ה-pooler לא תומך ב-prepared statements.

## פריסה ל-Cloud Run

```bash
gcloud services enable run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com cloudbuild.googleapis.com
printf '%s' "<DATABASE_URL>" | gcloud secrets create database-url --data-file=-
gcloud run deploy go-backend --source . --region europe-west1 --allow-unauthenticated \
  --set-secrets DATABASE_URL=database-url:latest --set-env-vars DB_SIMPLE_PROTOCOL=true
```

⚠️ לפני כל דבר אחר, מגדירים Budget Alert ב-Billing.

## צעדי למידה הבאים

- [ ] להחליף את ה-SQL הידני ב-`sqlc`
- [ ] בדיקות אינטגרציה מול Postgres אמיתי (testcontainers-go)
- [ ] אימות JWT של Supabase Auth ב-middleware, וקישור משימות למשתמש
- [ ] Pagination ו-filtering ל-`GET /tasks`
- [ ] פריסה אוטומטית ל-Cloud Run מ-GitHub Actions
