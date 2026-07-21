# Servicio de Tareas

Microservicio para autenticación de usuarios, autorización basada en roles,
revocación de sesiones, asignación y gestión del flujo de tareas, y comentarios sobre tareas.

## Tecnologías

- Go
- Gin
- PostgreSQL
- pgx/v4
- JWT
- bcrypt
- Docker

## Arquitectura

```text
Controlador HTTP -> Casos de uso -> Repositorio -> PostgreSQL
```

## Roles

- `ADMINISTRATOR`
- `EXECUTOR`
- `AUDITOR`

## Reglas de negocio principales

- Los usuarios nuevos deben cambiar su contraseña en el primer inicio de sesión.
- El primer inicio de sesión devuelve un token de propósito `password_change` de corta duración.
- El inicio de sesión normal devuelve un token de acceso (`access`).
- El logout revoca la sesión persistida.
- Solo los administradores pueden crear usuarios y asignar tareas.
- Las tareas solo pueden asignarse a usuarios con rol `EXECUTOR`.
- Administradores y auditores pueden listar todas las tareas.
- Los ejecutores solo listan las tareas que les fueron asignadas.
- Solo el ejecutor asignado puede cambiar el estado o eliminar una tarea.
- Las tareas vencidas no pueden cambiar de estado.
- Las tareas vencidas sí pueden recibir comentarios.

## Estados de tarea

```text
ASSIGNED
IN_PROGRESS
ON_HOLD
COMPLETED_SUCCESS
COMPLETED_ERROR
```

## Ejecución local (rápida)

```bash
cp .env.example .env
psql "$DATABASE_URL" -f migrations/001_init.sql
go mod tidy
go run ./cmd/api
```

## Controlador de base de datos

Este proyecto usa `github.com/jackc/pgx/v4` (pgx v4) como driver de PostgreSQL, compatible con `github.com/georgysavva/scany/pgxscan` para mapeo por nombre de campos.

## Entorno

Copia `.env.example` a `.env` y ajusta valores antes de ejecutar. Variables importantes:

- `DATABASE_URL` — cadena de conexión a Postgres (ej.: `postgres://tasks:tasks@postgres:5432/tasks?sslmode=disable` cuando usas compose)
- `JWT_SECRET` — secreto HMAC para firmar tokens
- `APP_PORT` — puerto HTTP (por defecto `8080`)
- `JWT_TTL_MINUTES` — TTL del token en minutos

## Ejecutar con Docker Compose

Levanta la pila completa (Postgres + API) con compose. Primero copia el archivo de entorno si no lo has hecho:

```bash
cp .env.example .env
docker compose up --build
```

Notas:
- En la primera ejecución el contenedor Postgres inicializará la base de datos usando `migrations/001_init.sql` (solo si el volumen está vacío).
- Para detener y eliminar contenedores (conservar volúmenes):

```bash
docker compose down
```

- Para detener y eliminar contenedores y volúmenes (borrar datos):

```bash
docker compose down -v
```

## Ejecutar con Docker (imagen única)

Construye la imagen y ejecuta el contenedor de la API (útil para pruebas rápidas):

```bash
docker build -t task-service:local .
docker run --rm -p 8080:8080 --env-file .env --name task-service task-service:local
```

Ten en cuenta que la API debe poder conectarse a una instancia de Postgres (usa `DATABASE_URL` para apuntar al servidor correcto).

## Ejecutar localmente (sin Docker)

Si prefieres ejecutar la API directamente en tu máquina:

1. Asegúrate de que Postgres esté en ejecución y que `DATABASE_URL` apunte a él (puedes usar una instalación local o el contenedor iniciado por separado).
2. Aplica las migraciones:

```bash
psql "$DATABASE_URL" -f migrations/001_init.sql
```

3. Instala dependencias y ejecuta:

```bash
go mod tidy
go run ./cmd/api
# o compila y ejecuta el binario
go build -o bin/task-service ./cmd/api
./bin/task-service
```

## Usuario inicial de desarrollo

```text
usuario: admin
contraseña: Admin123!
```

La contraseña debe cambiarse inmediatamente.

## Verificación

```bash
gofmt -w .
go vet ./...
go test ./...
go build ./cmd/api
```

## Ejemplos de API (curl)

A continuación se incluyen ejemplos `curl` para cada endpoint. Reemplaza `{{HOST}}` por tu host (p. ej. `http://localhost:8080`) y usa los tokens/IDs reales devueltos por la API.

- **Login — POST /api/v1/login**

```bash
curl -sS -X POST "{{HOST}}/api/v1/login" \
	-H "Content-Type: application/json" \
	-d '{"username":"admin","password":"Admin123!"}'
```

- **Logout — POST /api/v1/logout**

```bash
curl -sS -X POST "{{HOST}}/api/v1/logout" \
	-H "Authorization: Bearer <ACCESS_TOKEN>"
```

- **Crear usuario — POST /api/v1/users** (admin)

```bash
curl -sS -X POST "{{HOST}}/api/v1/users" \
	-H "Authorization: Bearer <ADMIN_ACCESS_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"username":"jdoe","full_name":"John Doe","temporary_password":"Str0ngP@ssw0rd!","roles":["EXECUTOR"]}'
```

- **Cambiar contraseña — PUT /api/v1/users/password** (usa el token `password_change` devuelto en el primer login)

```bash
curl -sS -X PUT "{{HOST}}/api/v1/users/password" \
	-H "Authorization: Bearer <PASSWORD_CHANGE_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"current_password":"Admin123!","new_password":"N3wStr0ngP@ss!"}'
```

- **Listar tareas — GET /api/v1/tasks**

```bash
curl -sS "{{HOST}}/api/v1/tasks" \
	-H "Authorization: Bearer <ACCESS_TOKEN>"
```

- **Crear tarea — POST /api/v1/tasks** (admin)

```bash
curl -sS -X POST "{{HOST}}/api/v1/tasks" \
	-H "Authorization: Bearer <ADMIN_ACCESS_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"title":"Prepare report","description":"Monthly report","due_date":"2026-08-01T12:00:00Z","executor_id":"<EXECUTOR_UUID>"}'
```

- **Obtener tarea — GET /api/v1/tasks/:id**

```bash
curl -sS "{{HOST}}/api/v1/tasks/<TASK_ID>" \
	-H "Authorization: Bearer <ACCESS_TOKEN>"
```

- **Actualizar tarea — PUT /api/v1/tasks/:id** (admin)

```bash
curl -sS -X PUT "{{HOST}}/api/v1/tasks/<TASK_ID>" \
	-H "Authorization: Bearer <ADMIN_ACCESS_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"title":"Updated title","description":"Updated","due_date":"2026-08-15T12:00:00Z"}'
```

- **Actualizar estado de tarea — PATCH /api/v1/tasks/:id/status**

```bash
curl -sS -X PATCH "{{HOST}}/api/v1/tasks/<TASK_ID>/status" \
	-H "Authorization: Bearer <ACCESS_OR_ADMIN_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"status":"IN_PROGRESS"}'
```

- **Eliminar tarea — DELETE /api/v1/tasks/:id** (admin)

```bash
curl -sS -X DELETE "{{HOST}}/api/v1/tasks/<TASK_ID>" \
	-H "Authorization: Bearer <ADMIN_ACCESS_TOKEN>"
```

- **Listar comentarios de tarea — GET /api/v1/tasks/:id/comments**

```bash
curl -sS "{{HOST}}/api/v1/tasks/<TASK_ID>/comments" \
	-H "Authorization: Bearer <ACCESS_TOKEN>"
```

- **Agregar comentario — POST /api/v1/tasks/:id/comments**

```bash
curl -sS -X POST "{{HOST}}/api/v1/tasks/<TASK_ID>/comments" \
	-H "Authorization: Bearer <ACCESS_TOKEN>" \
	-H "Content-Type: application/json" \
	-d '{"comment":"This task is ready for review."}'
```
