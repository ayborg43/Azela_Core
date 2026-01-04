// Example usage of GoSupabase JavaScript SDK
// This demonstrates how the SDK would be used in practice

// For Node.js
const { GoSupabase } = require('../dist/index.js');

// For ES6 modules (in a browser or with module support)
// import { GoSupabase } from '@gospabase/javascript-sdk';

// Initialize the client
const client = new GoSupabase({
  url: 'http://localhost:8081', // Default GoSupabase URL
  apiKey: 'your-api-key-here',
  projectID: 'your-project-id-here'
});

// Example function to demonstrate SDK usage
async function demonstrateSDK() {
  console.log('GoSupabase JavaScript SDK Usage Examples');
  
  try {
    // Authentication example
    console.log('\n--- Authentication ---');
    // const authResponse = await client.auth.login({
    //   email: 'user@example.com',
    //   password: 'password'
    // });
    // console.log('Login response:', authResponse);
    
    // Database example
    console.log('\n--- Database ---');
    // const dbResult = await client.database.executeQuery('SELECT * FROM users LIMIT 5');
    // console.log('Database query result:', dbResult);
    
    // Storage example
    console.log('\n--- Storage ---');
    // const uploadResult = await client.storage.uploadFile(
    //   'my-bucket',
    //   'example.txt',
    //   'Hello, World!',
    //   { contentType: 'text/plain' }
    // );
    // console.log('Upload result:', uploadResult);
    
    // Functions example
    console.log('\n--- Functions ---');
    // const functionResult = await client.functions.invokeFunction('hello-world', { name: 'World' });
    // console.log('Function result:', functionResult);
    
    // Realtime example
    console.log('\n--- Realtime ---');
    // await client.realtime.connect();
    // client.realtime.subscribe('test-topic', (payload) => {
    //   console.log('Received realtime message:', payload);
    // });
    
  } catch (error) {
    console.error('Error during SDK demonstration:', error.message);
  }
}

// Run the demonstration
demonstrateSDK();

module.exports = { demonstrateSDK };