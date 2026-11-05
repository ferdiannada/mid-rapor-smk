const path = require('path');

module.exports = {
  apps: [
    {
      name: 'rapor-smk-backend',
      cwd: path.join(__dirname, 'backend'),
      script: './bin/server',
      autorestart: true,
      restart_delay: 3000,
      max_restarts: 10,
      env: {
        APP_ENV: 'production',
        PORT: 8085,
      },
      env_development: {
        APP_ENV: 'development',
        PORT: 8085,
      },
    },
    {
      name: 'rapor-smk-frontend',
      cwd: path.join(__dirname, 'frontend'),
      script: 'npm',
      args: 'run preview -- --port 3006 --host 0.0.0.0',
      autorestart: true,
      restart_delay: 3000,
      max_restarts: 10,
      env: {
        NODE_ENV: 'production',
        VITE_API_TARGET: 'http://localhost:8085',
      },
      env_development: {
        NODE_ENV: 'development',
        args: 'run dev -- --host 0.0.0.0',
      },
    },
  ],
};

