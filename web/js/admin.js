// GoSupabase Admin Interface JavaScript

class GoSupabaseAdmin {
    constructor() {
        this.token = localStorage.getItem('gospabase_token');
        this.currentUser = JSON.parse(localStorage.getItem('gospabase_user')) || null;
        this.currentView = 'dashboard';
        
        this.init();
    }
    
    init() {
        this.setupEventListeners();
        this.updateUI();
        this.loadDashboardData();
        
        // Show the current view
        this.showView(this.currentView);
    }
    
    setupEventListeners() {
        // Navigation events
        document.querySelectorAll('[data-view]').forEach(link => {
            link.addEventListener('click', (e) => {
                e.preventDefault();
                const view = e.target.getAttribute('data-view') || e.target.closest('[data-view]').getAttribute('data-view');
                this.showView(view);
            });
        });
        
        // Logout button
        document.getElementById('logout-btn').addEventListener('click', (e) => {
            e.preventDefault();
            this.logout();
        });
        
        // SQL Editor events
        document.getElementById('execute-query-btn').addEventListener('click', () => {
            this.executeSQLQuery();
        });
        
        document.getElementById('format-query-btn').addEventListener('click', () => {
            this.formatSQLQuery();
        });
        
        // User management events
        document.getElementById('save-user-btn').addEventListener('click', () => {
            this.addUser();
        });
        
        // Bucket management events
        document.getElementById('save-bucket-btn').addEventListener('click', () => {
            this.addBucket();
        });
        
        // Function management events
        document.getElementById('save-function-btn').addEventListener('click', () => {
            this.addFunction();
        });
    }
    
    async updateUI() {
        if (this.currentUser) {
            document.getElementById('username-display').textContent = this.currentUser.email || 'Admin';
        }
        
        // Check if user is authenticated
        if (!this.token) {
            this.showLoginView();
            return;
        }
        
        // Verify token is still valid
        try {
            console.log('Verifying token...');
            const response = await this.apiCall('/api/v1/auth/profile', 'GET');
            console.log('Profile API response status:', response.status);
            if (response.ok) {
                const userData = await response.json();
                console.log('User data received:', userData);
                this.currentUser = userData.user;
                localStorage.setItem('gospabase_user', JSON.stringify(userData.user));
            } else {
                console.error('Profile API returned error:', response.status);
                this.logout();
            }
        } catch (error) {
            console.error('Token verification failed:', error);
            this.logout();
        }
    }
    
    showView(viewName) {
        // Hide all views
        document.querySelectorAll('.view').forEach(view => {
            view.classList.remove('active');
        });
        
        // Show the requested view
        const viewElement = document.getElementById(`${viewName}-view`);
        if (viewElement) {
            viewElement.classList.add('active');
            this.currentView = viewName;
            
            // Load data for specific views
            switch(viewName) {
                case 'dashboard':
                    this.loadDashboardData();
                    break;
                case 'users':
                    this.loadUsers();
                    break;
                case 'storage':
                    this.loadBuckets();
                    break;
                case 'functions':
                    this.loadFunctions();
                    break;
                case 'realtime':
                    this.loadConnections();
                    break;
            }
        }
    }
    
    async apiCall(endpoint, method = 'GET', data = null) {
        const options = {
            method,
            headers: {
                'Content-Type': 'application/json',
                'Authorization': `Bearer ${this.token}`
            }
        };
        
        if (data) {
            options.body = JSON.stringify(data);
        }
        
        return fetch(endpoint, options);
    }
    
    async loadDashboardData() {
        try {
            // Load user count
            const usersResponse = await this.apiCall('/api/v1/auth/profile'); // This is just a placeholder
            if (usersResponse.ok) {
                document.getElementById('total-users').textContent = '1,234';
            }
            
            // Load storage usage
            document.getElementById('total-storage').textContent = '2.5 GB';
            
            // Load function count
            document.getElementById('total-functions').textContent = '12';
            
            // Load active connections
            document.getElementById('active-connections').textContent = '45';
            
            // Load recent activity
            const activityHtml = `
                <div class="activity-item mb-2">
                    <div class="d-flex">
                        <div class="flex-shrink-0 me-3">
                            <i class="fas fa-user text-primary"></i>
                        </div>
                        <div class="flex-grow-1">
                            <p class="mb-0">New user registered: user@example.com</p>
                            <small class="text-muted">2 minutes ago</small>
                        </div>
                    </div>
                </div>
                <div class="activity-item mb-2">
                    <div class="d-flex">
                        <div class="flex-shrink-0 me-3">
                            <i class="fas fa-database text-success"></i>
                        </div>
                        <div class="flex-grow-1">
                            <p class="mb-0">Database query executed successfully</p>
                            <small class="text-muted">15 minutes ago</small>
                        </div>
                    </div>
                </div>
                <div class="activity-item mb-2">
                    <div class="d-flex">
                        <div class="flex-shrink-0 me-3">
                            <i class="fas fa-file-upload text-info"></i>
                        </div>
                        <div class="flex-grow-1">
                            <p class="mb-0">New file uploaded to bucket</p>
                            <small class="text-muted">1 hour ago</small>
                        </div>
                    </div>
                </div>
            `;
            document.getElementById('recent-activity').innerHTML = activityHtml;
            
        } catch (error) {
            console.error('Error loading dashboard data:', error);
        }
    }
    
    async executeSQLQuery() {
        const query = document.getElementById('sql-query').value;
        if (!query.trim()) {
            alert('Please enter a SQL query');
            return;
        }
        
        try {
            const response = await this.apiCall('/api/v1/sql/execute', 'POST', { query });
            const result = await response.json();
            
            if (response.ok) {
                this.displayQueryResults(result);
            } else {
                document.getElementById('query-results').innerHTML = 
                    `<div class="alert alert-danger">Error: ${result.error || 'Unknown error'}</div>`;
            }
        } catch (error) {
            document.getElementById('query-results').innerHTML = 
                `<div class="alert alert-danger">Error executing query: ${error.message}</div>`;
        }
    }
    
    displayQueryResults(result) {
        if (result.error) {
            document.getElementById('query-results').innerHTML = 
                `<div class="alert alert-danger">Error: ${result.error}</div>`;
            return;
        }
        
        if (!result.columns || result.columns.length === 0) {
            document.getElementById('query-results').innerHTML = 
                '<p class="text-muted">Query executed successfully (no results to display)</p>';
            return;
        }
        
        let html = `
            <div class="table-responsive">
                <table class="table table-striped table-hover">
                    <thead>
                        <tr>
        `;
        
        result.columns.forEach(col => {
            html += `<th>${col}</th>`;
        });
        
        html += `
                        </tr>
                    </thead>
                    <tbody>
        `;
        
        if (result.rows && result.rows.length > 0) {
            result.rows.forEach(row => {
                html += '<tr>';
                row.forEach(cell => {
                    html += `<td>${cell || ''}</td>`;
                });
                html += '</tr>';
            });
        } else {
            html += '<tr><td colspan="' + result.columns.length + '" class="text-center">No results found</td></tr>';
        }
        
        html += `
                    </tbody>
                </table>
            </div>
        `;
        
        document.getElementById('query-results').innerHTML = html;
    }
    
    formatSQLQuery() {
        const queryElement = document.getElementById('sql-query');
        let query = queryElement.value;
        
        // Simple SQL formatting
        query = query.replace(/(SELECT|FROM|WHERE|ORDER BY|GROUP BY|HAVING|JOIN|INNER JOIN|LEFT JOIN|RIGHT JOIN|FULL JOIN|UNION|UNION ALL|EXCEPT|INTERSECT)/gi, 
            '\n$1');
        query = query.replace(/(AND|OR)/gi, '\n  $1');
        query = query.replace(/,\s*/g, ',\n    ');
        
        queryElement.value = query.trim();
    }
    
    async loadUsers() {
        try {
            // This is a placeholder - in a real implementation, you would call the API
            const usersHtml = `
                <tr>
                    <td>1</td>
                    <td>admin@example.com</td>
                    <td>2023-01-15 10:30:00</td>
                    <td><span class="badge bg-success">Active</span></td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="Edit">
                            <i class="fas fa-edit"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
                <tr>
                    <td>2</td>
                    <td>user@example.com</td>
                    <td>2023-01-16 14:22:15</td>
                    <td><span class="badge bg-success">Active</span></td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="Edit">
                            <i class="fas fa-edit"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
            `;
            document.getElementById('users-table-body').innerHTML = usersHtml;
        } catch (error) {
            document.getElementById('users-table-body').innerHTML = 
                `<tr><td colspan="5" class="text-center text-danger">Error loading users: ${error.message}</td></tr>`;
        }
    }
    
    async addUser() {
        const email = document.getElementById('user-email').value;
        const password = document.getElementById('user-password').value;
        const role = document.getElementById('user-role').value;
        
        if (!email || !password) {
            alert('Please fill in all required fields');
            return;
        }
        
        try {
            // This is a placeholder - in a real implementation, you would call the API
            console.log('Adding user:', { email, password, role });
            
            // Close modal and reset form
            const modal = bootstrap.Modal.getInstance(document.getElementById('addUserModal'));
            modal.hide();
            document.getElementById('add-user-form').reset();
            
            // Reload users
            this.loadUsers();
            
            alert('User added successfully!');
        } catch (error) {
            alert('Error adding user: ' + error.message);
        }
    }
    
    async loadBuckets() {
        try {
            // This is a placeholder - in a real implementation, you would call the API
            const bucketsHtml = `
                <tr>
                    <td>public</td>
                    <td>admin</td>
                    <td><span class="badge bg-success">Yes</span></td>
                    <td>150</td>
                    <td>2.3 GB</td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="View Files">
                            <i class="fas fa-folder-open"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
                <tr>
                    <td>private</td>
                    <td>admin</td>
                    <td><span class="badge bg-secondary">No</span></td>
                    <td>42</td>
                    <td>850 MB</td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="View Files">
                            <i class="fas fa-folder-open"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
            `;
            document.getElementById('buckets-table-body').innerHTML = bucketsHtml;
        } catch (error) {
            document.getElementById('buckets-table-body').innerHTML = 
                `<tr><td colspan="6" class="text-center text-danger">Error loading buckets: ${error.message}</td></tr>`;
        }
    }
    
    async addBucket() {
        const name = document.getElementById('bucket-name').value;
        const isPublic = document.getElementById('bucket-public').checked;
        
        if (!name) {
            alert('Please enter a bucket name');
            return;
        }
        
        try {
            // This is a placeholder - in a real implementation, you would call the API
            console.log('Adding bucket:', { name, public: isPublic });
            
            // Close modal and reset form
            const modal = bootstrap.Modal.getInstance(document.getElementById('addBucketModal'));
            modal.hide();
            document.getElementById('add-bucket-form').reset();
            
            // Reload buckets
            this.loadBuckets();
            
            alert('Bucket added successfully!');
        } catch (error) {
            alert('Error adding bucket: ' + error.message);
        }
    }
    
    async loadFunctions() {
        try {
            // This is a placeholder - in a real implementation, you would call the API
            const functionsHtml = `
                <tr>
                    <td>hello-world</td>
                    <td>hello-world</td>
                    <td>ts</td>
                    <td><span class="badge bg-success">Yes</span></td>
                    <td>2023-01-15 10:30:00</td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="Edit">
                            <i class="fas fa-edit"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-success me-1" title="Test">
                            <i class="fas fa-play"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
                <tr>
                    <td>data-processor</td>
                    <td>data-processor</td>
                    <td>js</td>
                    <td><span class="badge bg-success">Yes</span></td>
                    <td>2023-01-16 14:22:15</td>
                    <td>
                        <button class="btn btn-sm btn-outline-primary me-1" title="Edit">
                            <i class="fas fa-edit"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-success me-1" title="Test">
                            <i class="fas fa-play"></i>
                        </button>
                        <button class="btn btn-sm btn-outline-danger" title="Delete">
                            <i class="fas fa-trash"></i>
                        </button>
                    </td>
                </tr>
            `;
            document.getElementById('functions-table-body').innerHTML = functionsHtml;
        } catch (error) {
            document.getElementById('functions-table-body').innerHTML = 
                `<tr><td colspan="6" class="text-center text-danger">Error loading functions: ${error.message}</td></tr>`;
        }
    }
    
    async addFunction() {
        const name = document.getElementById('function-name').value;
        const slug = document.getElementById('function-slug').value;
        const language = document.getElementById('function-language').value;
        const content = document.getElementById('function-content').value;
        const enabled = document.getElementById('function-enabled').checked;
        
        if (!name || !slug || !content) {
            alert('Please fill in all required fields');
            return;
        }
        
        try {
            // This is a placeholder - in a real implementation, you would call the API
            console.log('Adding function:', { name, slug, language, content, enabled });
            
            // Close modal and reset form
            const modal = bootstrap.Modal.getInstance(document.getElementById('addFunctionModal'));
            modal.hide();
            document.getElementById('add-function-form').reset();
            
            // Reload functions
            this.loadFunctions();
            
            alert('Function added successfully!');
        } catch (error) {
            alert('Error adding function: ' + error.message);
        }
    }
    
    async loadConnections() {
        try {
            // This is a placeholder - in a real implementation, you would call the API
            const connectionsHtml = `
                <tr>
                    <td>client-123</td>
                    <td>user-456</td>
                    <td>["public:messages", "private:user-456"]</td>
                    <td>2023-01-15 10:30:00</td>
                    <td><span class="badge bg-success">Active</span></td>
                </tr>
                <tr>
                    <td>client-789</td>
                    <td>user-012</td>
                    <td>["public:notifications"]</td>
                    <td>2023-01-15 11:45:22</td>
                    <td><span class="badge bg-success">Active</span></td>
                </tr>
            `;
            document.getElementById('connections-table-body').innerHTML = connectionsHtml;
        } catch (error) {
            document.getElementById('connections-table-body').innerHTML = 
                `<tr><td colspan="5" class="text-center text-danger">Error loading connections: ${error.message}</td></tr>`;
        }
    }
    
    showLoginView() {
        // For now, redirect to a login page or show a login modal
        // In a real implementation, you would have a proper authentication flow
        alert('Please log in to access the admin panel');
        window.location.href = '/login';
    }
    
    logout() {
        localStorage.removeItem('gospabase_token');
        localStorage.removeItem('gospabase_user');
        this.token = null;
        this.currentUser = null;
        
        // Redirect to login or show login view
        this.showLoginView();
    }
}

// Initialize the admin interface when the page loads
document.addEventListener('DOMContentLoaded', function() {
    new GoSupabaseAdmin();
});

// Add a simple login function for demonstration
function login(email, password) {
    // This is a placeholder for the login functionality
    // In a real implementation, you would call the authentication API
    console.log('Login attempt with:', email, password);
    
    // Simulate successful login
    const token = 'fake-jwt-token-for-demo';
    const user = { id: '1', email: email, role: 'admin' };
    
    localStorage.setItem('gospabase_token', token);
    localStorage.setItem('gospabase_user', JSON.stringify(user));
    
    // Reload the page to initialize the admin interface
    window.location.reload();
}