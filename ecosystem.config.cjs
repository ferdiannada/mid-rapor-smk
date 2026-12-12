const path = require('path');

// Frontend static assets (frontend/dist) are served directly by Nginx in production
// for multi-worker concurrency, gzip compression, and immutable asset caching.
module.exports = {
  apps: [
    {
      name: 'rapor-smk-backend',
      cwd: path.join(__dirname, 'backend'),
      script: './bin/server',
      exec_mode: 'fork',
      instances: 1,
      autorestart: true,
      restart_delay: 3000,
      max_restarts: 10,
      kill_timeout: 20000,
      listen_timeout: 10000,
      max_memory_restart: '1G',
      env: {
        APP_ENV: 'production',
        PORT: Number(process.env.PORT) || 8080,
      },
      env_development: {
        APP_ENV: 'development',
        PORT: Number(process.env.PORT) || 8080,
      },
    },
  ],
};

