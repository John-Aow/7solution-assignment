# User Management API

RESTful API สำหรับจัดการผู้ใช้ พัฒนาด้วย Go, MongoDB และ JWT (HS256)

## Requirements

เลือกติดตั้งได้ 1 แบบ:

- **รันด้วย Docker Compose (แนะนำ):** ติดตั้ง [Docker Desktop](https://www.docker.com/products/docker-desktop/) ที่เปิดใช้งาน Docker Engine และ Docker Compose ได้
- **รัน Go โดยตรง:** Go `1.26+`, MongoDB `6+` ที่กำลังทำงานอยู่ และ `curl` สำหรับทดลองเรียก API (หรือใช้ Swagger UI แทน `curl`)

ไม่จำเป็นต้องติดตั้ง Go หรือ MongoDB บนเครื่อง หากเลือกใช้ Docker Compose เพราะ image ของ API และ MongoDB จะถูกสร้าง/ดาวน์โหลดให้โดย Docker

## Installation

Clone โปรเจกต์และเข้าไปยังโฟลเดอร์:

```bash
git clone <repository-url>
cd 7solution
```

ตรวจสอบเครื่องมือที่ติดตั้ง:

```bash
go version       # ต้องเป็น 1.26 ขึ้นไป หากรัน Go โดยตรง
docker --version # ต้องมี หากรันด้วย Docker Compose
docker compose version
```

## Run with Docker Compose

สร้างไฟล์ `.env` ที่ root ของโปรเจกต์ โดยใช้ secret คนละค่ากัน:

```bash
cat > .env <<'EOF'
JWT_ACCESS_SECRET=replace-with-a-long-random-access-secret
JWT_REFRESH_SECRET=replace-with-a-long-random-refresh-secret
EOF
```

Docker Compose จะสร้าง default admin ให้อัตโนมัติด้วยค่าเริ่มต้น:

```text
Email:    admin@example.com
Password: admin12345
```

แนะนำให้กำหนด credential ใหม่ใน `.env` ก่อนใช้งานจริง:

```text
DEFAULT_ADMIN_EMAIL=your-admin@example.com
DEFAULT_ADMIN_PASSWORD=replace-with-a-strong-password
```

สำหรับใช้งานจริง ควรสร้าง secret แบบสุ่มแทนค่าตัวอย่าง:

```bash
openssl rand -hex 32
openssl rand -hex 32
```

นำค่าที่ได้ไปใส่ใน `JWT_ACCESS_SECRET` และ `JWT_REFRESH_SECRET` ตามลำดับ แล้วรัน:

```bash
docker compose up --build
```

API จะเปิดที่ `http://localhost:8080` และ MongoDB จะเปิดที่ `localhost:27017` หากต้องการรันเบื้องหลังให้เติม `-d`:

```bash
docker compose up --build -d
```

หยุด service:

```bash
docker compose down
```

## Run Go directly

ต้องมี MongoDB ทำงานอยู่ที่ `mongodb://localhost:27017` ก่อน จากนั้นติดตั้ง dependency และตั้งค่า environment variables:

```bash
go mod download

export JWT_ACCESS_SECRET="$(openssl rand -hex 32)"
export JWT_REFRESH_SECRET="$(openssl rand -hex 32)"
export MONGO_URI="mongodb://localhost:27017"
export MONGO_DATABASE="user_management"
# Optional: bootstrap admin เมื่อรัน Go โดยตรง
export DEFAULT_ADMIN_EMAIL="admin@example.com"
export DEFAULT_ADMIN_PASSWORD="admin12345"

go run ./cmd/api
```

ถ้าไม่มี `openssl` ให้กำหนด secret แบบสุ่มที่ปลอดภัยด้วยวิธีอื่น โดย `JWT_ACCESS_SECRET` และ `JWT_REFRESH_SECRET` ต้องไม่เหมือนกัน

ตรวจสอบว่า API ทำงานแล้ว:

```bash
curl http://localhost:8080/healthz
```

ควรได้ผลลัพธ์:

```json
{"status":"ok"}
```

## Configuration

ตัวแปรที่รองรับ:

| Variable | Default |
|---|---|
| `HTTP_PORT` | `8080` |
| `MONGO_URI` | `mongodb://localhost:27017` |
| `MONGO_DATABASE` | `user_management` |
| `JWT_ACCESS_SECRET` | required |
| `JWT_REFRESH_SECRET` | required; must differ from access secret |
| `JWT_EXPIRATION` | `24h` |
| `JWT_REFRESH_EXPIRATION` | `168h` |
| `SHUTDOWN_TIMEOUT` | `10s` |
| `DEFAULT_ADMIN_EMAIL` | empty; Docker Compose defaults to `admin@example.com` |
| `DEFAULT_ADMIN_PASSWORD` | empty; Docker Compose defaults to `admin12345` |

`JWT_ACCESS_SECRET` และ `JWT_REFRESH_SECRET` เป็น signing secret สำหรับให้ server สร้าง/ตรวจสอบ token ไม่ใช่ JWT token ที่นำไปใส่ใน `Authorization` header และไม่ควร commit ค่า secret ลง Git

## Roles and permissions

ระบบมี 2 role:

| Role | สิทธิ์แก้ไขข้อมูลผู้ใช้ |
|---|---|
| `user` | แก้ไขได้เฉพาะข้อมูลของตัวเอง (`PATCH /api/v1/users/{id}` โดย `{id}` ต้องตรงกับ `sub` ใน JWT) |
| `admin` | แก้ไขข้อมูลผู้ใช้ได้ทุกคน |

- ผู้ใช้ที่สมัครผ่าน `POST /api/v1/auth/register` จะได้ role `user` เสมอ และไม่สามารถส่ง `role` เพื่อยกระดับสิทธิ์ได้
- `role` จะถูกเก็บใน MongoDB และใส่ใน access/refresh JWT ตอน login
- การแก้ไขผ่าน `PATCH` เปลี่ยนได้เฉพาะ `name` และ `email`; ไม่สามารถเปลี่ยน role ผ่าน endpoint นี้ได้
- `POST /api/v1/users` ไม่ระบุ `role` จะสร้างเป็น `user`; การระบุ `"role":"admin"` ต้องใช้ admin token มิฉะนั้นจะได้ `403 Forbidden`

### Bootstrap admin คนแรก

เมื่อใช้ Docker Compose ระบบจะสร้างหรือ promote account ตาม `DEFAULT_ADMIN_EMAIL` เป็น admin ทุกครั้งที่ API start และทำงานแบบ idempotent หากมี account นี้เป็น admin อยู่แล้วจะไม่สร้างซ้ำและไม่เปลี่ยน password

ถ้ารัน Go โดยตรง ให้กำหนด `DEFAULT_ADMIN_EMAIL` และ `DEFAULT_ADMIN_PASSWORD` ก่อน `go run ./cmd/api` เช่นเดียวกับตัวอย่างด้านบน

ถ้าต้องการ promote ผู้ใช้อื่นโดยตรงใน MongoDB:

เมื่อใช้ Docker Compose:

```bash
docker compose exec mongodb mongosh user_management --eval \
  'db.users.updateOne({email:"alice@example.com"}, {$set:{role:"admin"}})'
```

เมื่อรัน MongoDB ในเครื่อง:

```bash
mongosh "mongodb://localhost:27017/user_management" --eval \
  'db.users.updateOne({email:"alice@example.com"}, {$set:{role:"admin"}})'
```

จากนั้น login ใหม่ด้วยผู้ใช้ดังกล่าว ห้ามใช้ access token เดิม เพราะ token เดิมยังมี role `user`

## วิธีรับ JWT token

ต้องสร้างผู้ใช้ก่อน แล้ว login เพื่อรับ token:

1. Register ผู้ใช้ใหม่ (ไม่ต้องใช้ JWT)

```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice","email":"alice@example.com","password":"password123"}'
```

2. Login ด้วย email และ password เดิม

```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","password":"password123"}'
```

ผลลัพธ์จะมี token 2 ชนิด:

```json
{"token":"<access-jwt-token>","refresh_token":"<refresh-jwt-token>"}
```

ให้ใช้ค่า `token` เป็น **access token** กับ protected endpoints:

```bash
export TOKEN='<access-jwt-token>'
curl http://localhost:8080/api/v1/users \
  -H "Authorization: Bearer $TOKEN"
```

เมื่อ access token หมดอายุ ให้ใช้ค่า `refresh_token` ขอ token ชุดใหม่ (ห้ามใช้ refresh token เรียก `/api/v1/users`):

```bash
curl -X POST http://localhost:8080/api/v1/auth/refresh \
  -H 'Content-Type: application/json' \
  -d '{"refresh_token":"<refresh-jwt-token>"}'
```

## Design

- ใช้ hexagonal-style structure: domain, application services, ports และ adapters
- MongoDB repository ซ่อนอยู่หลัง `UserRepository` interface เพื่อให้ unit test mock persistence ได้
- `email` มี unique index ใน MongoDB
- password ถูก bcrypt hash ก่อนบันทึก และไม่ถูกส่งออกใน response/log
- ทุก endpoint ใต้ `/api/v1/users` ต้องส่ง JWT ที่ถูกต้อง
- role `user` แก้ไขได้เฉพาะข้อมูลของตัวเอง และ role `admin` แก้ไขข้อมูลของผู้ใช้คนใดก็ได้

## Test and quality checks

```bash
go test ./...
go vet ./...
gofmt -w $(rg --files -g '*.go')
```

Unit tests use fake repositories; a MongoDB instance is not required to run them.

## Swagger / OpenAPI

เมื่อ API ทำงานแล้ว เปิด Swagger UI ที่ [http://localhost:8080/swagger/](http://localhost:8080/swagger/) และ OpenAPI document ที่ [http://localhost:8080/swagger/openapi.yaml](http://localhost:8080/swagger/openapi.yaml)

สำหรับ protected endpoints ให้ login ก่อน จากนั้นกด **Authorize** และวาง JWT ที่ได้จาก `/api/v1/auth/login` ลงใน Bearer token field

## API examples

Update a user:

```bash
curl -X PATCH http://localhost:8080/api/v1/users/<user-id> \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"Alice Smith"}'
```

Delete a user:

```bash
curl -X DELETE http://localhost:8080/api/v1/users/<user-id> \
  -H "Authorization: Bearer $TOKEN"
```

## Endpoints

| Method | Path | JWT |
|---|---|---|
| `GET` | `/healthz` | No |
| `POST` | `/api/v1/auth/register` | No |
| `POST` | `/api/v1/auth/login` | No |
| `POST` | `/api/v1/auth/refresh` | Refresh token |
| `POST` | `/api/v1/users` | Yes |
| `GET` | `/api/v1/users` | Yes |
| `GET` | `/api/v1/users/{id}` | Yes |
| `PATCH` | `/api/v1/users/{id}` | Yes; user แก้ได้เฉพาะตัวเอง, admin แก้ได้ทุกคน |
| `DELETE` | `/api/v1/users/{id}` | Yes |

## Operational behavior

The service logs HTTP method, path, status and elapsed time for each request. A background goroutine counts all users every 10 seconds. `SIGINT` and `SIGTERM` initiate graceful HTTP shutdown; its background worker shares the application context and exits with it.
