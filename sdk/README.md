# GoSupabase SDKs

This directory contains SDKs for multiple languages to interact with GoSupabase - a Supabase alternative built with Go.

## Available SDKs

### JavaScript SDK
- **Location**: `javascript/`
- **Features**: Full support for authentication, database operations, storage, serverless functions, and realtime capabilities
- **Installation**: `npm install @gospabase/javascript-sdk`
- **Usage**: See [JavaScript SDK README](javascript/README.md) for detailed usage instructions

### Python SDK
- **Location**: `python/`
- **Features**: Full support for authentication, database operations, storage, serverless functions, and realtime capabilities
- **Installation**: `pip install gospabase`
- **Usage**: See [Python SDK README](python/README.md) for detailed usage instructions

## API Coverage

Both SDKs provide comprehensive access to GoSupabase features:

- **Authentication**: User registration, login, profile management, password reset, OTP, MFA
- **Database**: SQL query execution, table operations, migrations, backups
- **Storage**: File upload/download, bucket management, image transformation
- **Functions**: Serverless function management, versioning, secrets
- **Realtime**: WebSocket connections, pub/sub messaging, database change subscriptions

## Development

To contribute to the SDKs:

1. Make changes to the source files in the respective language directories
2. For JavaScript SDK, run `npm run build` to compile TypeScript to JavaScript
3. For Python SDK, ensure code follows Python best practices
4. Update documentation as needed
5. Test against a running GoSupabase instance

## License

Both SDKs are released under the MIT License.