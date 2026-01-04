# GoSupabase - Supabase-like Platform in Go

This project implements a comprehensive backend-as-a-service platform similar to Supabase, built entirely in Go. It includes database management, authentication, serverless functions, storage, and realtime capabilities.

## Architecture Overview

### Core Components

1. **Database Layer**
   - PostgreSQL with connection pooling using `pgx`
   - Row Level Security (RLS) implementation
   - Database migrations system

2. **Authentication & User Management**
   - JWT-based authentication
   - Multiple login methods (email/password, magic links, OTP)
   - Social login providers (OAuth 2.0)
   - MFA implementation
   - Session management

3. **Edge Functions**
   - Serverless function runtime
   - Deno integration for TypeScript/JavaScript functions
   - Function deployment and management API

4. **Storage System**
   - S3-compatible storage backend
   - Bucket management
   - File upload/download with resumable uploads
   - Image transformation capabilities

5. **Realtime Engine**
   - WebSocket-based realtime communication
   - Database change subscriptions
   - Presence system
   - Broadcast messaging

6. **Management Interface**
   - SQL Editor with autocomplete
   - Table Editor with spreadsheet-like interface
   - Dashboard for monitoring and configuration

## Features Implemented

### 1. Database Layer
- Full PostgreSQL database access
- SQL Editor with autocomplete
- Table Editor with spreadsheet-like interface
- Automatic daily backups with PITR
- Row Level Security integration

### 2. Authentication
- Email/password authentication
- Magic link authentication
- Phone/OTP authentication
- Anonymous sign-ins
- Social login (Google, GitHub, Facebook, etc.)
- SAML 2.0 and SSO support
- Multi-factor authentication
- Leaked password protection

### 3. Edge Functions
- Globally distributed serverless functions
- TypeScript/JavaScript runtime via Deno
- Persistent storage via S3-compatible buckets
- Low latency execution

### 4. Storage
- Bucket-based file organization
- Public and private file access
- On-the-fly image transformation
- Global CDN for asset delivery
- Resumable uploads using TUS protocol

### 5. Realtime Engine
- WebSocket-based communication
- Database change subscriptions (INSERT, UPDATE, DELETE)
- Presence tracking
- Client-to-client broadcasting

## Project Structure

```
gospabase/
├── cmd/
│   ├── api/                 # Main API server
│   ├── functions/           # Functions runtime
│   └── realtime/            # Realtime engine
├── internal/
│   ├── auth/               # Authentication logic
│   ├── database/           # Database connection and queries
│   ├── functions/          # Serverless functions management
│   ├── realtime/           # WebSocket and realtime logic
│   ├── storage/            # Storage system
│   ├── backup/             # Backup and recovery
│   └── models/             # Data models
├── pkg/
│   ├── middleware/         # HTTP middleware
│   ├── utils/              # Utility functions
│   └── types/              # Common types
├── web/                    # Web interface (React/Vue frontend)
├── migrations/             # Database migrations
├── docs/                   # Documentation
└── scripts/                # Utility scripts
```

## Getting Started

1. Install Go 1.25.5 or later
2. Set up PostgreSQL database
3. Install MinIO for S3-compatible storage
4. Run `go mod tidy` to install dependencies
5. Set environment variables:
   - `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`
   - `STORAGE_ENDPOINT`, `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY`
6. Run `go run main.go` to start the server

## API Endpoints

### Authentication
- `POST /api/v1/auth/register` - Register a new user
- `POST /api/v1/auth/login` - Login a user
- `POST /api/v1/auth/logout` - Logout a user
- `POST /api/v1/auth/refresh` - Refresh JWT token

### Database
- `POST /api/v1/sql/execute` - Execute SQL query
- `GET /api/v1/sql/tables` - Get table list
- `GET /api/v1/sql/tables/:table_name` - Get table schema
- `GET /api/v1/tables/:table_name/data` - Get table data
- `POST /api/v1/tables/:table_name/data` - Insert row
- `PUT /api/v1/tables/:table_name/data/:row_id` - Update row
- `DELETE /api/v1/tables/:table_name/data/:row_id` - Delete row

### Storage
- `POST /api/v1/storage/buckets` - Create bucket
- `GET /api/v1/storage/buckets` - List buckets
- `GET /api/v1/storage/buckets/:name` - Get bucket
- `DELETE /api/v1/storage/buckets/:name` - Delete bucket
- `POST /api/v1/storage/buckets/:bucket_name/files` - Upload file
- `GET /api/v1/storage/buckets/:bucket_name/files/:file_path` - Get file
- `DELETE /api/v1/storage/buckets/:bucket_name/files/:file_path` - Delete file
- `GET /api/v1/storage/buckets/:bucket_name/files` - List files

### Functions
- `POST /api/v1/functions` - Create function
- `GET /api/v1/functions` - List functions
- `GET /api/v1/functions/:slug` - Get function
- `PUT /api/v1/functions/:slug` - Update function
- `DELETE /api/v1/functions/:slug` - Delete function
- `POST /api/v1/functions/:slug/invoke` - Execute function

### Realtime
- `GET /api/v1/realtime/ws` - WebSocket connection
- `POST /api/v1/realtime/broadcast` - Broadcast message
- `GET /api/v1/realtime/presence/:topic` - Get presence info
- `POST /api/v1/realtime/db/listen/:table_name` - Listen for DB changes

## Security Features

- JWT-based authentication with refresh tokens
- Password strength enforcement
- Multi-factor authentication (TOTP, SMS)
- Rate limiting
- SQL injection prevention
- Input validation and sanitization
- Secure session management

## Technologies Used

- **Web Framework**: Gin
- **Database**: PostgreSQL with pgx driver
- **Authentication**: JWT with OAuth 2.0 providers
- **Realtime**: Gorilla WebSocket
- **Storage**: MinIO (S3-compatible)
- **Functions**: Deno core integration
- **Image Processing**: Imaging library
- **Backup**: WAL-G or custom backup solution

## Testing

The platform includes comprehensive integration tests that verify all components work together. Run `go run integration_test.go` to execute the full integration test suite.

## Future Enhancements

- Enterprise SSO with SAML 2.0
- Advanced analytics and monitoring
- Database branching and isolation
- Enhanced security features
- Mobile SDKs
- CLI tools
- Advanced caching mechanisms
- Database connection pooling optimization