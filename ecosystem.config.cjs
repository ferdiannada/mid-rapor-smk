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
        PORT: 8080,
      },
      env_development: {
        APP_ENV: 'development',
        PORT: 8080,
      },
    },
    {
      name: 'rapor-smk-frontend',
      cwd: path.join(__dirname, 'frontend'),
      script: 'npm',
      args: 'run preview -- --port 3000 --host 0.0.0.0',
      autorestart: true,
      restart_delay: 3000,
      max_restarts: 10,
      env: {
        NODE_ENV: 'production',
      },
      env_development: {
        NODE_ENV: 'development',
        args: 'run dev -- --host 0.0.0.0',
      },
    },
  ],
};

