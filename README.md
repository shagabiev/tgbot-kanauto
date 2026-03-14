# Telegram Bot for Auto Dealership Communication

A Telegram bot built with Go for managing request communication between departments in an auto dealership (ОП, ПСО, ТО).

## Project Structure

```
.
├── main.go                          # Bot initialization and long polling
├── go.mod                           # Go module definition
├── go.sum                           # Dependency checksums
│
├── config/
│   └── config.go                    # Configuration management
│
├── pkg/
│   └── logger/
│       └── logger.go                # Structured logging
│
├── internal/
│   ├── models/
│   │   └── domain.go                # Domain models (User, Request, statuses)
│   │
│   ├── repositories/                # Data access layer
│   │   ├── database.go              # DB connection
│   │   ├── user.go                  # User CRUD operations
│   │   └── request.go               # Request CRUD operations + race-safe assignment
│   │
│   ├── services/                    # Business logic layer
│   │   ├── user.go                  # User service (registration, validation)
│   │   └── request.go               # Request service (workflow, permissions)
│   │
│   └── handlers/                    # Message and callback handlers
│       ├── commands.go              # /start, /help, /my_requests, /active, /new
│       └── callbacks.go             # Inline button callbacks
│
├── migrations/
│   └── 001_init.sql                 # Database schema
│
├── .env.example                     # Environment template
├── .gitignore                       # Git ignore rules
└── README.md                        # This file
```

## Database Schema

### users
| Field | Type | Constraints |
|-------|------|-------------|
| id | BIGSERIAL | PRIMARY KEY |
| telegram_id | BIGINT | NOT NULL, UNIQUE |
| username | VARCHAR(255) | NOT NULL |
| department | VARCHAR(50) | NOT NULL (ОП, ПСО, ТО) |
| position | VARCHAR(50) | NOT NULL |
| registered_at | TIMESTAMP | NOT NULL, DEFAULT NOW() |

**Indices:** `telegram_id` (UNIQUE), for fast user lookups

### requests
| Field | Type | Constraints |
|-------|------|-------------|
| id | BIGSERIAL | PRIMARY KEY |
| author_id | BIGINT | NOT NULL, FK -> users.id |
| author_dept | VARCHAR(50) | NOT NULL (ОП or ПСО only) |
| text | TEXT | NOT NULL |
| photo_path | VARCHAR(500) | Nullable |
| status | VARCHAR(50) | NOT NULL DEFAULT 'created' |
| executor_id | BIGINT | Nullable, FK -> users.id |
| result_photo_path | VARCHAR(500) | Nullable |
| created_at | TIMESTAMP | NOT NULL, DEFAULT NOW() |
| updated_at | TIMESTAMP | NOT NULL, DEFAULT NOW() |

**Indices:** `author_id`, `executor_id`, `status`, `author_dept` (query optimization)

## Request Workflow

```
created ──→ in_progress ──→ done
  ↓
canceled
```

**Transitions:**
- `created` → `in_progress`: First TO employee to click "Take in work" wins
- `in_progress` → `done`: Only executor can complete
- `created` → `canceled`: Only author can cancel (race-safe DB update)

## Commands

| Command | Role | Action |
|---------|------|--------|
| `/start` | Any | Register or show status |
| `/help` | Registered | Show command help |
| `/my_requests` | All | View own requests |
| `/active` | TO, Managers | View active requests |
| `/new` | ОП/ПСО | Create new request |

## Access Control

| Action | ОП Manager | ПСО Manager | TO Employee | Manager |
|--------|-----------|-----------|-----------|---------|
| Create request | ✅ | ✅ | ❌ | ❌ |
| View own | ✅ | ✅ | ❌ | ❌ |
| Take in work | ❌ | ❌ | ✅ | ❌ |
| Complete | ❌ | ❌ | ✅ | ❌ |
| Cancel (created) | ✅ (own only) | ✅ (own only) | ❌ | ❌ |
| View active | ❌ | ❌ | ✅ (all) | ✅ (dept only) |

## Installation & Setup

### Prerequisites
- Go 1.21+
- PostgreSQL
- Telegram Bot token (from @BotFather)

### Steps

1. **Clone and install dependencies:**
```bash
cd c:\dev\Projects\tgbot-kanauto
go mod download
```

2. **Create PostgreSQL database:**
```bash
createdb tgbot
psql tgbot < migrations/001_init.sql
```

3. **Configure environment:**
```bash
cp .env.example .env
# Edit .env with your BOT_TOKEN and DATABASE_URL
```

4. **Run the bot:**
```bash
go run main.go
```

Or build and run:
```bash
go build -o bot.exe
.\bot.exe
```

## User Registration Flow

1. User sends `/start`
2. Bot shows department selection (ОП, ПСО, ТО)
3. Based on department, user selects position:
   - ОП: МОП (Manager) or РОП (Chief)
   - ПСО: МПСО (Manager) or РПСО (Chief)
   - ТО: Сотрудник (Employee) or РТО (Chief)
4. Bot stores: `telegram_id`, `username`, `department`, `position`
5. User cannot re-register

## Request Creation (ОП/ПСО)

1. User sends `/new`
2. User types request text
3. Bot confirms with request ID and cancel button
4. Request is **immediately broadcast** to all ТО employees
5. Author can cancel only if status = `created`

## TO Workflow

### Taking a Request
1. ТО sees broadcast with "Take in work" button
2. First to click gets it (race-safe via DB update with status check)
3. Status → `in_progress`, `executor_id` set
4. One ТО can have multiple requests simultaneously
5. Second click on same request fails gracefully

### Completing
1. ТО with active request sees "Complete" button
2. Clicks "Complete"
3. Status → `done`
4. Request becomes read-only

## Race Condition Protection

**Assignment logic** (atomic DB-level):
```sql
UPDATE requests 
SET executor_id = $1, status = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $3 AND status = $4
```

Only succeeds if `status = 'created'`. Returns `RowsAffected = 0` on conflict.

**Implementation:**
- Multiple goroutines can attempt assignment simultaneously
- DB enforces atomicity
- First update wins, others get `sql.ErrNoRows`
- Returns error to user ("already taken")

## State Machine

User state tracked per user ID:
- `StateNone`: Not waiting for input
- `StateWaitingForRequest`: Waiting for request text

Atomic state transitions prevent race conditions between message handler and callback handler.

## Configuration

**Environment variables** (`.env`):
```
BOT_TOKEN=your_bot_token_here
DATABASE_URL=postgresql://user:password@localhost:5432/tgbot?sslmode=disable
LOG_LEVEL=info
```

## Long Polling

Bot uses Telegram's long polling (no webhooks):
```go
u := tgbotapi.NewUpdate(0)
u.Timeout = 60
updates := bot.GetUpdatesChan(u)
```

- Non-blocking message handling (goroutines)
- Callback queries acknowledged immediately
- 60-second timeout per request

## Key Implementation Details

### Departments & Positions
```go
DeptOP, DeptPSO, DeptTO

Position validation prevents invalid combinations
e.g., ОП cannot be ТО employee
```

### Request Status
- `created`: Waiting for TO to take
- `canceled`: Author canceled
- `in_progress`: TO is working on it
- `done`: Completed, read-only

### Permissions
Enforced at service layer and handler layer.
Only TO sees all requests.
Only author sees their own requests.
Managers see their department's requests.

## No Features (As Required)

❌ No Docker/deployment  
❌ No SLA/deadlines  
❌ No history/archive  
❌ No audit logs  
❌ No photo handling (optional, not implemented)  
❌ No OP ↔ PSO communication  
❌ No manager confirmation needed  

## Testing

1. Create PostgreSQL database and run migrations
2. Get Telegram bot token from @BotFather
3. Set `BOT_TOKEN` and `DATABASE_URL` in `.env`
4. Run bot: `go run main.go`
5. Send `/start` to bot
6. Register as ОП/ПСО manager and create request
7. Register as ТО employee to see and take request

