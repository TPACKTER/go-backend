# go-backend

פרויקט למידה ל-Go ול-Backend: REST API לניהול משימות, עם Postgres (מקומי או Supabase), שרץ על Cloud Run של GCP.

## מבנה

```
cmd/api/            נקודת הכניסה: config, חיבור DB, migrations, שרת HTTP, graceful shutdown
cmd/devtoken/       מייצר טוקן לפיתוח מקומי, בלי צורך בפרויקט Supabase
internal/config/    טעינת הגדרות ממשתני סביבה
internal/auth/      אימות JWT של Supabase ו-middleware ששם את ה-user ID ב-context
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

כל ה-routes של `/tasks` דורשים header בצורה `Authorization: Bearer <access token>`. כל משתמש רואה רק את המשימות שלו. משימה של משתמש אחר מחזירה 404, כדי לא לחשוף שהיא קיימת.

| Method | Path          | Body                     |
|--------|---------------|--------------------------|
| GET    | /healthz      |                          |
| GET    | /tasks        |                          |
| POST   | /tasks        | `{"title": "..."}`       |
| GET    | /tasks/{id}   |                          |
| PATCH  | /tasks/{id}   | `{"done": true}`         |
| DELETE | /tasks/{id}   |                          |

```bash
TOKEN=$(make token)
curl -H "Authorization: Bearer $TOKEN" -X POST localhost:8080/tasks -d '{"title":"ללמוד Go"}'
```

## איך האימות עובד

1. הלקוח (אתר או אפליקציה) מתחבר דרך Supabase Auth ומקבל **access token**, שהוא JWT.
2. הלקוח שולח את הטוקן לשרת שלנו ב-header `Authorization`.
3. ה-middleware ב-`internal/auth` בודק את החתימה ואת התוקף (`exp`), ושה-`aud` הוא `authenticated` וה-`iss` הוא הפרויקט שלנו.
4. ה-`sub` בטוקן הוא ה-ID של המשתמש. הוא נשמר ב-`context`, וכל שאילתה מסננת לפיו (`WHERE user_id = $1`).

שני מצבי אימות, בוחרים אחד לפי משתנה סביבה:
- `SUPABASE_URL`: מאמת עם המפתחות הציבוריים של הפרויקט (JWKS, ES256/RS256). זו ברירת המחדל בפרויקטי Supabase חדשים, ואין סוד לשמור בשרת.
- `SUPABASE_JWT_SECRET`: מאמת HS256 עם סוד משותף. מתאים לפיתוח מקומי עם `make token`, או לפרויקט Supabase שעדיין משתמש ב-legacy JWT secret.

ה-migration מפעיל **RLS** על הטבלה בלי policies. ככה ה-Data API של Supabase, שחושף טבלאות ב-schema `public`, לא יכול לקרוא אותה עם ה-anon key. השרת שלנו מתחבר כבעלים של הטבלה, ו-RLS לא חל עליו.

## חיבור ל-Supabase

1. יוצרים פרויקט ב-supabase.com.
2. בלשונית Connect מעתיקים את ה-connection string של **Transaction pooler** (פורט 6543).
3. ב-`.env` מגדירים `DATABASE_URL` עם הכתובת הזו, ו-`DB_SIMPLE_PROTOCOL=true`, כי ה-pooler לא תומך ב-prepared statements.
4. מגדירים `SUPABASE_URL=https://<project-ref>.supabase.co` ומוחקים את `SUPABASE_JWT_SECRET`.

## פריסה ל-Cloud Run

```bash
gcloud services enable run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com cloudbuild.googleapis.com
printf '%s' "<DATABASE_URL>" | gcloud secrets create database-url --data-file=-
gcloud run deploy go-backend --source . --region europe-west1 --allow-unauthenticated \
  --set-secrets DATABASE_URL=database-url:latest \
  --set-env-vars DB_SIMPLE_PROTOCOL=true,SUPABASE_URL=https://<project-ref>.supabase.co
```

⚠️ לפני כל דבר אחר, מגדירים Budget Alert ב-Billing.

## צעדי למידה הבאים

- [ ] להחליף את ה-SQL הידני ב-`sqlc`
- [ ] בדיקות אינטגרציה מול Postgres אמיתי (testcontainers-go)
- [x] אימות JWT של Supabase Auth ב-middleware, וקישור משימות למשתמש
- [ ] Pagination ו-filtering ל-`GET /tasks`
- [ ] פריסה אוטומטית ל-Cloud Run מ-GitHub Actions
