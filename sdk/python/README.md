# GoSupabase Python SDK

The official Python SDK for GoSupabase - a Supabase alternative built with Go.

## Installation

```bash
pip install gospabase
```

## Quick Start

```python
from gospabase import GoSupabase

# Initialize the client
client = GoSupabase(
    url="https://your-gospabase-instance.com",
    api_key="your-api-key",
    project_id="your-project-id"
)

# Example: Authenticate a user
auth_response = client.auth.login("user@example.com", "password")
print(f"User authenticated: {auth_response}")

# Example: Execute a database query
db_result = client.database.execute_query("SELECT * FROM users LIMIT 10")
print(f"Query result: {db_result}")

# Example: Upload a file to storage
with open("example.txt", "rb") as f:
    file_content = f.read()
    
upload_result = client.storage.upload_file(
    bucket_name="my-bucket",
    file_path="example.txt",
    file_content=file_content
)
print(f"File uploaded: {upload_result}")

# Example: Invoke a serverless function
function_result = client.functions.invoke_function("my-function", {"param": "value"})
print(f"Function result: {function_result}")
```

## API Reference

### Authentication

```python
# Register a new user
user = client.auth.register("email@example.com", "password")

# Login a user
auth_data = client.auth.login("email@example.com", "password")

# Get user profile
profile = client.auth.get_user_profile()

# Update user profile
updated_profile = client.auth.update_profile({
    "full_name": "John Doe",
    "avatar_url": "https://example.com/avatar.jpg"
})
```

### Database

```python
# Execute a SQL query
result = client.database.execute_query(
    "SELECT * FROM users WHERE age > $1",
    params=[18]
)

# Get data from a table
users = client.database.get_table_data("users", limit=10)

# Insert a row
new_user = client.database.insert_row("users", {
    "name": "John Doe",
    "email": "john@example.com"
})

# Update a row
updated_user = client.database.update_row("users", "user-id-123", {
    "name": "Jane Doe"
})

# Delete a row
client.database.delete_row("users", "user-id-123")
```

### Storage

```python
# Create a bucket
bucket = client.storage.create_bucket("my-bucket", is_public=True)

# Upload a file
with open("image.jpg", "rb") as f:
    file_content = f.read()
    
result = client.storage.upload_file(
    bucket_name="my-bucket",
    file_path="images/image.jpg",
    file_content=file_content,
    content_type="image/jpeg"
)

# Download a file
file_bytes = client.storage.get_file("my-bucket", "images/image.jpg")

# List files in a bucket
files = client.storage.list_files("my-bucket", prefix="images/")
```

### Functions

```python
# Create a function
func = client.functions.create_function(
    name="hello-world",
    code="export default (req, res) => { res.json({ message: 'Hello World!' }); }",
    language="javascript"
)

# Invoke a function
result = client.functions.invoke_function("hello-world", {"name": "World"})

# Create a function secret
client.functions.create_function_secret(
    function_id="func-id-123",
    secret_name="API_KEY",
    secret_value="your-secret-value"
)
```

### Realtime

```python
# Connect to realtime service
client.realtime.connect()

# Subscribe to a topic
def on_message(payload):
    print(f"Received message: {payload}")

client.realtime.subscribe("my-topic", on_message)

# Broadcast a message
client.realtime.broadcast("my-topic", {"event": "user_joined", "user_id": "123"})
```

## License

MIT