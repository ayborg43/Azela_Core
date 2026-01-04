# GoSupabase JavaScript SDK

The official JavaScript SDK for GoSupabase - a Supabase alternative built with Go.

## Installation

### Node.js
```bash
npm install @gospabase/javascript-sdk
```

### Browser
```html
<script src="https://unpkg.com/@gospabase/javascript-sdk/dist/index.js"></script>
```

## Quick Start

```javascript
import { GoSupabase } from '@gospabase/javascript-sdk';

// Initialize the client
const client = new GoSupabase({
  url: 'https://your-gospabase-instance.com',
  apiKey: 'your-api-key',
  projectID: 'your-project-id'
});

// Example: Authenticate a user
try {
  const authResponse = await client.auth.login({
    email: 'user@example.com',
    password: 'password'
  });
  console.log('User authenticated:', authResponse);
} catch (error) {
  console.error('Authentication failed:', error);
}

// Example: Execute a database query
try {
  const dbResult = await client.database.executeQuery('SELECT * FROM users LIMIT 10');
  console.log('Query result:', dbResult);
} catch (error) {
  console.error('Database query failed:', error);
}

// Example: Upload a file to storage
try {
  const file = new File(['Hello, world!'], 'example.txt', { type: 'text/plain' });
  const uploadResult = await client.storage.uploadFile(
    'my-bucket',
    'example.txt',
    file
  );
  console.log('File uploaded:', uploadResult);
} catch (error) {
  console.error('File upload failed:', error);
}

// Example: Invoke a serverless function
try {
  const functionResult = await client.functions.invokeFunction('my-function', { param: 'value' });
  console.log('Function result:', functionResult);
} catch (error) {
  console.error('Function invocation failed:', error);
}
```

## API Reference

### Authentication

```javascript
// Register a new user
const user = await client.auth.register({
  email: 'email@example.com',
  password: 'password',
  confirmPassword: 'password'
});

// Login a user
const authData = await client.auth.login({
  email: 'email@example.com',
  password: 'password'
});

// Get user profile
const profile = await client.auth.getUserProfile();

// Update user profile
const updatedProfile = await client.auth.updateProfile({
  full_name: 'John Doe',
  avatar_url: 'https://example.com/avatar.jpg'
});

// Change password
await client.auth.changePassword('current-password', 'new-password');

// Send password reset
await client.auth.sendPasswordReset('email@example.com');

// Reset password
await client.auth.resetPassword('reset-token', 'new-password');

// Confirm email
await client.auth.confirmEmail('confirmation-token');

// Generate OTP
const otpData = await client.auth.generateOTP();

// Verify OTP
const otpResult = await client.auth.verifyOTP('123456');
```

### Database

```javascript
// Execute a SQL query
const result = await client.database.executeQuery(
  'SELECT * FROM users WHERE age > $1',
  [18]
);

// Get data from a table
const users = await client.database.getTableData('users', { limit: 10 });

// Insert a row
const newUser = await client.database.insertRow('users', {
  name: 'John Doe',
  email: 'john@example.com'
});

// Update a row
const updatedUser = await client.database.updateRow('users', 'user-id-123', {
  name: 'Jane Doe'
});

// Delete a row
await client.database.deleteRow('users', 'user-id-123');

// Run database migrations
const migrationResult = await client.database.runMigrations();

// Get applied migrations
const appliedMigrations = await client.database.getAppliedMigrations();

// Create a table
await client.database.createTable('new_table', [
  { name: 'id', type: 'uuid', nullable: false },
  { name: 'name', type: 'varchar(255)', nullable: false }
]);

// Add a column to a table
await client.database.addColumn('users', 'phone', 'varchar(20)', true);

// Create a backup
const backup = await client.database.createBackup('backup-name', 'Backup description');

// Restore from backup
const restoreResult = await client.database.restoreBackup('backup-id');
```

### Storage

```javascript
// Create a bucket
const bucket = await client.storage.createBucket('my-bucket', true); // true for public

// Upload a file
const file = new File([/* file content */], 'image.jpg', { type: 'image/jpeg' });
const uploadResult = await client.storage.uploadFile(
  'my-bucket',
  'images/image.jpg',
  file,
  { contentType: 'image/jpeg' }
);

// Download a file
const fileBlob = await client.storage.getFile('my-bucket', 'images/image.jpg');

// Delete a file
await client.storage.deleteFile('my-bucket', 'images/image.jpg');

// List files in a bucket
const files = await client.storage.listFiles('my-bucket', 'images/');

// Get a presigned URL
const presignedUrl = await client.storage.getPresignedURL(
  'my-bucket',
  'images/image.jpg',
  7200 // expires in 2 hours
);

// Transform an image
const transformedImage = await client.storage.transformImage(
  'my-bucket',
  'images/image.jpg',
  {
    width: 300,
    height: 200,
    quality: 80,
    format: 'webp',
    fit: 'cover'
  }
);

// Transform an image from URL
const transformedFromUrl = await client.storage.transformImageFromURL(
  'https://example.com/image.jpg',
  {
    width: 300,
    height: 200,
    quality: 80,
    format: 'webp'
  }
);

// Get image metadata
const metadata = await client.storage.getImageMetadata('my-bucket', 'images/image.jpg');
```

### Functions

```javascript
// Create a function
const func = await client.functions.createFunction(
  'hello-world',
  'export default (req, res) => { res.json({ message: "Hello World!" }); }',
  'javascript'
);

// Get a function
const funcDetails = await client.functions.getFunction('hello-world');

// Update a function
const updatedFunc = await client.functions.updateFunction('hello-world', {
  code: 'export default (req, res) => { res.json({ message: "Updated Hello World!" }); }'
});

// Delete a function
await client.functions.deleteFunction('hello-world');

// List functions
const functionsList = await client.functions.listFunctions();

// Invoke a function
const result = await client.functions.invokeFunction('hello-world', { name: 'World' });

// Create a function secret
await client.functions.createFunctionSecret(
  'func-id-123',
  'API_KEY',
  'your-secret-value'
);

// Get function secrets
const secrets = await client.functions.getFunctionSecrets('func-id-123');

// Create a function version
const version = await client.functions.createFunctionVersion(
  'func-id-123',
  'updated function code',
  'v1.1.0'
);

// Get function versions
const versions = await client.functions.getFunctionVersions('func-id-123');

// Activate a version
const activationResult = await client.functions.activateVersion(
  'func-id-123',
  'version-id-456'
);
```

### Realtime

```javascript
// Connect to realtime service
await client.realtime.connect();

// Subscribe to a topic
client.realtime.subscribe('my-topic', (payload) => {
  console.log('Received message:', payload);
});

// Subscribe to table changes
client.realtime.subscribeToTableChanges('users', (payload) => {
  console.log('User table changed:', payload);
});

// Listen for database changes
await client.realtime.listenForDBChanges('users');

// Unsubscribe from a topic
client.realtime.unsubscribe('my-topic');

// Broadcast a message
await client.realtime.broadcast('my-topic', { event: 'user_joined', user_id: '123' });

// Get presence information
const presence = await client.realtime.getPresence('my-topic');

// Disconnect from realtime service
client.realtime.disconnect();
```

## License

MIT