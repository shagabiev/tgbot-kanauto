# Architecture & Implementation Guide

## Final Deliverables Summary

✅ **Project Structure** - Complete layered architecture  
✅ **Database Schema** - Normalized, indexed schema  
✅ **Go Code** - Compiles, fully functional  
✅ **Registration** - Secure, non-repeatable registration  
✅ **Request Workflow** - State machine with proper transitions  
✅ **Race Conditions** - DB-level atomic updates  
✅ **Long Polling** - Goroutine-safe message handling  
✅ **Permissions** - Role-based access control  

---

## 1. Project Structure

```
tgbot-kanauto/
├── main.go                          # Entry point, polling loop
├── go.mod                           
├── go.sum                           
├── config/
│   └── config.go                    # Load from environment
├── pkg/
│   └── logger/
│       └── logger.go                # Simple structured logging
├── internal/
│   ├── models/
│   │   └── domain.go                # Types: User, Request, Department, Position
│   ├── repositories/                # Data layer (CRUD + transactions)
│   │   ├── database.go              # DB connection wrapper
│   │   ├── user.go                  # User operations + GetAllByDepartment
│   │   └── request.go               # Request CRUD + AssignExecutor (race-safe)
│   ├── services/                    # Business logic layer
│   │   ├── user.go                  # Register, validation, permissions
│   │   └── request.go               # Create, complete, cancel, permissions
│   └── handlers/                    # Telegram message handlers
│       ├── commands.go              # /start /help /my_requests /active /new
│       └── callbacks.go             # Inline button callbacks (dept, pos, take, etc)
├── migrations/
│   └── 001_init.sql                 # Schema: users, requests
├── .env.example                     
├── .gitignore                       
└── README.md                        
```

---

## 2. Data Model

### Departments
```go
const (
    DeptOP  = "OP"   // Отдел продаж (Sales)
    DeptPSO = "PSO"  // Постпродажное обслуживание (Service)
    DeptTO  = "TO"   // Транспортный отдел (Transport)
)
```

### Positions
```go
const (
    PosMOP   = "MOP"   // Manager OP
    PosMPSO  = "MPSO"  // Manager PSO
    PosTO    = "TO"    // TO Employee
    PosROП   = "ROP"   // Chief OP
    PosRPSO  = "RPSO"  // Chief PSO
    PosRTO   = "RTO"   // Chief TO
)
```

### Request Status
```go
const (
    StatusCreated    = "created"     // Initial
    StatusCanceled   = "canceled"    // Author canceled
    StatusInProgress = "in_progress" // TO took it
    StatusDone       = "done"        // Completed
)
```

---

## 3. Database Schema

### users
```sql
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    telegram_id BIGINT NOT NULL UNIQUE,
    username VARCHAR(255) NOT NULL,
    department VARCHAR(50) NOT NULL,
    position VARCHAR(50) NOT NULL,
    registered_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_users_telegram_id ON users(telegram_id);
```

### requests
```sql
CREATE TABLE requests (
    id BIGSERIAL PRIMARY KEY,
    author_id BIGINT NOT NULL REFERENCES users(id),
    author_dept VARCHAR(50) NOT NULL,
    text TEXT NOT NULL,
    photo_path VARCHAR(500),
    status VARCHAR(50) NOT NULL DEFAULT 'created',
    executor_id BIGINT REFERENCES users(id),
    result_photo_path VARCHAR(500),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_requests_author_id ON requests(author_id);
CREATE INDEX idx_requests_executor_id ON requests(executor_id);
CREATE INDEX idx_requests_status ON requests(status);
CREATE INDEX idx_requests_author_dept ON requests(author_dept);
```

---

## 4. Request Workflow & State Machine

### Transitions
```
User creates request
    ↓
Status = created
    ↓
Broadcast to all TO employees with "Take in work" button
    ↓
[Author Path]              [TO Path]
  Cancel (only if created)    Race to click "Take in work"
    ↓                         ↓
  Status = canceled       Status = in_progress
                          executor_id = first_to_click
                              ↓
                          Click "Complete"
                              ↓
                          Status = done (read-only)
```

### Race Condition Protection

**Problem:** Multiple TO employees click "Take in work" simultaneously

**Solution:** Atomic DB update with status check
```sql
UPDATE requests 
SET executor_id = $1, status = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $3 AND status = $4
```

**Execution:**
1. Multiple goroutines execute same query with different executor IDs
2. DB executes updates sequentially (ACID)
3. First UPDATE succeeds (status matches)
4. Subsequent UPDATES fail (status no longer `'created'`)
5. Go code checks `RowsAffected()`:
   - 0 rows = someone else won, return error to user
   - 1 row = success

---

## 5. Permission Matrix

### Create Request
- ✅ ОП Manager (PosMOP)
- ✅ ПСО Manager (PosMPSO)
- ❌ TO Employee
- ❌ Any Chief

**Enforced in:** `RequestService.CreateRequest()`

### View Own Requests
- ✅ ОП/ПСО managers (authors only)

**Query:** `GetUserRequests(author_id)` - filters by author_id

### View Active Requests
- ✅ TO Account (all active)
- ✅ Managers (department only)

**Logic:**
- TO: `GetActiveRequests()` - status IN ('created', 'in_progress')
- ROP: `GetDepartmentRequests(DeptOP)` 
- RPSO: `GetDepartmentRequests(DeptPSO)`
- RTO: `GetActiveRequests()`

### Take in Work
- ✅ TO Employees only
- ❌ Managers
- ❌ ОП/ПСО

**Enforced in:** `handleTakeRequest()` checks `user.Department == DeptTO`

### Complete Request
- ✅ Assigned executor (executor_id == userID)
- ✅ Status must be `in_progress`
- ❌ Others

**Enforced in:** `CanUserCompleteRequest()` - checks both conditions

### Cancel Request
- ✅ Author only
- ✅ Status must be `created` (race-safe)
- ❌ After status changes

**Enforced in:** 
- Handler checks `author_id == userId`
- DB ensures status == 'created' before update

---

## 6. Registration Flow

```
User: /start
  ↓
Bot: Department selection (inline kbd)
  ↓ [User clicks dept]
Bot: Position selection (inline kbd, filtered by dept)
  ↓ [User clicks position]
Bot: Stores (telegram_id, username, dept, position)
Bot: "✅ Registration successful"
  ↓
Next: User can use /new, /my_requests, etc
```

### Registration State
- **Stateless**: No in-memory state needed
- **Fail-safe**: If user restarts mid-flow, just start over
- **DB constraint**: `telegram_id UNIQUE` prevents re-registration

---

## 7. Request Creation Flow (ОП/ПСО Manager)

```
Manager: /new
  ↓
Bot: "📝 Send request text:"
  ↓ [Set user state = StateWaitingForRequest]
  ↓ [Manager sends text]
  ↓
Handler: `handleRequestCreation()`
  - Create request (status = 'created')
  - Return request ID and cancel button to manager
  - **Broadcast to ALL TO employees**
    ↓
    TO sees: "Request #123: <text>" with "Take in work" button
```

### Broadcast Logic
```go
func broadcastToTO(req *Request) {
    toUsers := GetDepartmentUsers(DeptTO)  // All ТО
    for each toUser {
        Send message with "Take in work" button
    }
}
```

---

## 8. TO Workflow

### Take In Work
```
TO: Sees "Request #123: ..." with "Take in work" button
  ↓ [Clicks button]
  ↓
DB: UPDATE requests SET executor_id = TO.ID, status = 'in_progress'
    WHERE id = 123 AND status = 'created'
  ↓
[Race: Multiple TO click simultaneously]
  - First wins (row updated)
  - Others fail (RowsAffected = 0)
  ↓
TO (winner): "✅ Request taken in progress!"
TO (loser): "❌ Request already taken by another executor"
```

### Complete
```
TO (executor): Sees "Request #123: ..." with "🎯 Complete" button
  ↓ [Clicks button]
  ↓
DB: UPDATE requests SET status = 'done' WHERE id = 123
  ↓
TO: "✅ Request completed!"
  ↓
Request becomes read-only
```

---

## 9. Handlers Layer

### Message Handlers (`commands.go`)

| Command | Flow |
|---------|------|
| `/start` | Check if registered → show dept selection |
| `/help` | Show role-specific commands |
| `/my_requests` | List user's own requests |
| `/active` | List active (TO sees all, managers see dept) |
| `/new` | Set state to `StateWaitingForRequest` |
| Text (StateWaitingForRequest) | Create request, broadcast to TO |

### Callback Handlers (`callbacks.go`)

| Data | Flow |
|------|------|
| `dept_OP` | Store dept, show position selection |
| `pos_MOP` | Register user, finish auth |
| `take_<ID>` | Assign request (atomic), verify permission |
| `complete_<ID>` | Mark done, verify executor |
| `cancel_<ID>` | Cancel (race-safe), verify author |

---

## 10. Long Polling Implementation

### Polling Loop (`main.go`)
```go
func startBotPolling(botCtx) {
    u := tgbotapi.NewUpdate(0)
    u.Timeout = 60
    updates := bot.GetUpdatesChan(u)
    
    for update := range updates {
        if update.Message != nil {
            go handlers.RouteMessage(update.Message)
        }
        if update.CallbackQuery != nil {
            go handlers.RouteCallback(update.CallbackQuery)
        }
    }
}
```

**Key Points:**
- Non-blocking (goroutines)
- 60-second timeout per poll
- Goroutine-safe message routing
- Callback acknowledged immediately: `bot.Request(NewCallback(query.ID, ""))`

---

## 11. Concurrency & Thread Safety

### State Management
```go
type BotContext struct {
    UserStates map[int64]UserState  // User input states
    stateMutex sync.RWMutex         // Protects map
}

func (ctx) GetUserState(userID) UserState {
    ctx.stateMutex.RLock()
    defer ctx.stateMutex.RUnlock()
    return ctx.UserStates[userID]
}
```

### Database-Level Safety
- **AssignExecutor**: Atomic UPDATE with status check
- **Cancel**: UPDATE with status constraint
- **Complete**: Direct UPDATE (only executor accesses)

### No Race Conditions
- ✅ Multiple TO clicking "Take" → DB handles
- ✅ Author canceling while TO claims → Status check prevents
- ✅ Multiple messages from same user → State machine handles
- ✅ Message + Callback simultaneously → Independent handlers

---

## 12. Required Restrictions (Enforced)

| Requirement | Implementation | Verification |
|-------------|-----------------|--------------|
| Golang only | No external services | ✅ Pure Go |
| Telegram Bot API | go-telegram-bot-api v5 | ✅ Direct API |
| OP → TO, PSO → TO | Department checks | ✅ Enforced |
| No OP ↔ PSO | Create checks dept | ✅ Only OP/PSO create |
| One TO handles multiple | No limit in DB | ✅ No constraint |
| No SLA/deadlines | No fields stored | ✅ Schema clean |
| No archive | Status = done is final | ✅ Read-only after done |
| No audit logs | No logging table | ✅ None present |
| Race-safe "take" | Atomic DB update | ✅ Status check enforced |
| Long polling | GetUpdatesChan | ✅ No webhooks |
| No Docker | No Dockerfile | ✅ None present |
| No deployment | No systemd/service files | ✅ None present |

---

## 13. Error Handling

### User-Facing Errors
- Not registered → "❌ Please use /start to register first"
- Invalid role → "❌ Only OP and PSO can create requests"
- Already taken → "❌ Request already taken by another executor"
- Cannot cancel → "❌ You cannot cancel this request"

### Logged Errors
- DB connection → Fatal, exit
- Registration failure → Log + notify user
- Request creation failure → Log + notify user
- Take request failure → Log + notify user

---

## 14. Testing Scenarios

### Scenario 1: Full Workflow
1. Register as ОП Manager
2. Create request #1
3. Register as ТО Employee
4. See broadcast, click "Take in work"
5. Click "Complete"
6. Status = 'done'

### Scenario 2: Race Condition
1. Register 2 ТО Employees (A, B)
2. Create request
3. A and B click "Take in work" simultaneously
4. A wins (first UPDATE)
5. B gets "already taken"

### Scenario 3: Cancel
1. ОП creates request
2. Requests until TO takes it
3. ОП cancels before TO clicks
4. Request removed from TO's active list
5. TO cannot see "Take in work" button anymore

---

## 15. Configuration

### Environment Variables
```
BOT_TOKEN=123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11
DATABASE_URL=postgresql://user:password@localhost:5432/tgbot?sslmode=disable
LOG_LEVEL=info
```

### Defaults
- `DATABASE_URL`: `postgresql://localhost/tgbot?sslmode=disable`
- `LOG_LEVEL`: `info`
- `BOT_TOKEN`: Required (no default)

---

## 16. Next Steps (Not Implemented)

- Photo storage/retrieval
- User profiles
- Request history
- Analytics dashboard
- Admin panel
- Support for message editing
- Support for inline queries
