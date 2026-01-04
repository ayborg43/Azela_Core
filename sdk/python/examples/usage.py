"""
Example usage of GoSupabase Python SDK
This demonstrates how the SDK would be used in practice
"""

from gospabase import GoSupabase

def demonstrate_sdk():
    print("GoSupabase Python SDK Usage Examples")
    
    # Initialize the client
    client = GoSupabase(
        url='http://localhost:8081',  # Default GoSupabase URL
        api_key='your-api-key-here',
        project_id='your-project-id-here'
    )
    
    try:
        # Authentication example
        print("\n--- Authentication ---")
        # auth_response = client.auth.login('user@example.com', 'password')
        # print(f"Login response: {auth_response}")
        
        # Database example
        print("\n--- Database ---")
        # db_result = client.database.execute_query('SELECT * FROM users LIMIT 5')
        # print(f"Database query result: {db_result}")
        
        # Storage example
        print("\n--- Storage ---")
        # with open('example.txt', 'w') as f:
        #     f.write('Hello, World!')
        # 
        # with open('example.txt', 'rb') as f:
        #     upload_result = client.storage.upload_file(
        #         'my-bucket',
        #         'example.txt',
        #         f.read(),
        #         content_type='text/plain'
        #     )
        # print(f"Upload result: {upload_result}")
        
        # Functions example
        print("\n--- Functions ---")
        # function_result = client.functions.invoke_function('hello-world', {'name': 'World'})
        # print(f"Function result: {function_result}")
        
        # Realtime example
        print("\n--- Realtime ---")
        # client.realtime.connect()
        # def on_message(payload):
        #     print(f"Received realtime message: {payload}")
        # 
        # client.realtime.subscribe('test-topic', on_message)
        
    except Exception as e:
        print(f"Error during SDK demonstration: {str(e)}")

if __name__ == "__main__":
    demonstrate_sdk()