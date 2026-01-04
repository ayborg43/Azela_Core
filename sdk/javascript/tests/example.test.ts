import { GoSupabase } from '../src/index';

// Example test showing how to use the SDK
describe('GoSupabase JavaScript SDK', () => {
  const client = new GoSupabase({
    url: 'http://localhost:8081', // Default GoSupabase URL
    apiKey: 'test-api-key',
    projectID: 'test-project-id'
  });

  test('should initialize client correctly', () => {
    expect(client).toBeDefined();
    expect(client.auth).toBeDefined();
    expect(client.database).toBeDefined();
    expect(client.storage).toBeDefined();
    expect(client.functions).toBeDefined();
    expect(client.realtime).toBeDefined();
  });

  test('should be able to set project ID', () => {
    const newProjectId = 'new-test-project';
    client.setProjectID(newProjectId);
    expect(client.getProjectID()).toBe(newProjectId);
  });

  // Note: These tests would require a running GoSupabase instance to actually work
  // The following are just examples of how the API would be used
  
  test('authentication example', async () => {
    // Example of how authentication would work
    try {
      const user = await client.auth.register({
        email: 'test@example.com',
        password: 'password123'
      });
      console.log('Registered user:', user);
    } catch (error) {
      console.log('Registration would fail without a real server:', error);
    }
  });

  test('database example', async () => {
    // Example of how database operations would work
    try {
      const result = await client.database.executeQuery('SELECT 1 as test');
      console.log('Database query result:', result);
    } catch (error) {
      console.log('Database query would fail without a real server:', error);
    }
  });

  test('storage example', async () => {
    // Example of how storage operations would work
    try {
      // This would require a real server and proper file
      console.log('Storage operations would work with a real server');
    } catch (error) {
      console.log('Storage operations would fail without a real server:', error);
    }
  });

  test('functions example', async () => {
    // Example of how functions would work
    try {
      const result = await client.functions.invokeFunction('test-function', { param: 'value' });
      console.log('Function result:', result);
    } catch (error) {
      console.log('Function invocation would fail without a real server:', error);
    }
  });
});