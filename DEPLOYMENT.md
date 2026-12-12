# Panduan Deployment Server Linux: Rapor SMK (PM2 + Redis + PostgreSQL + Nginx)

Dokumen ini berisi panduan lengkap langkah demi langkah untuk melakukan deploy sistem **Rapor SMK (Kurikulum Merdeka)** dari GitHub ke server Linux (Ubuntu 22.04 / 24.04 LTS atau Debian 12). 

Pada panduan ini, **Backend Go** dikelola dan diawasi menggunakan **PM2**, **Frontend React (hasil build statis `frontend/dist`)** dilayani langsung oleh **Nginx** untuk performa caching & konkurensi optimal, sementara **Redis** dan **PostgreSQL** berjalan sebagai layanan sistem mandiri.

---

## Daftar Isi
1. [Arsitektur & Topologi Layanan](#1-arsitektur--topologi-layanan)
2. [Tahap 1: Pembaruan Server & Dependensi Dasar](#tahap-1-pembaruan-server--dependensi-dasar)
3. [Tahap 2: Instalasi & Konfigurasi Redis](#tahap-2-instalasi--konfigurasi-redis)
4. [Tahap 3: Instalasi & Konfigurasi PostgreSQL](#tahap-3-instalasi--konfigurasi-postgresql)
5. [Tahap 4: Instalasi Chromium Headless (Render Cetak PDF)](#tahap-4-instalasi-chromium-headless-render-cetak-pdf)
6. [Tahap 5: Instalasi Golang, Node.js, dan PM2](#tahap-5-instalasi-golang-nodejs-dan-pm2)
7. [Tahap 6: Clone Repository & Konfigurasi Environment (.env)](#tahap-6-clone-repository--konfigurasi-environment-env)
8. [Tahap 7: Build Backend & Eksekusi Migrasi Database](#tahap-7-build-backend--eksekusi-migrasi-database)
9. [Tahap 8: Build Frontend](#tahap-8-build-frontend)
10. [Tahap 9: Menjalankan Sistem Menggunakan PM2](#tahap-9-menjalankan-sistem-menggunakan-pm2)
11. [Tahap 10: Konfigurasi Nginx Reverse Proxy](#tahap-10-konfigurasi-nginx-reverse-proxy)
12. [Tahap 11: Firewall & SSL (Opsional)](#tahap-11-firewall--ssl-opsional)
13. [Verifikasi Sistem & Kredensial Login Bawaan](#verifikasi-sistem--kredensial-login-bawaan)
14. [Prosedur Pembaruan Kode (Update / Git Pull)](#prosedur-pembaruan-kode-update--git-pull)

---

## 1. Arsitektur & Topologi Layanan

```text
               [ Klien / Peramban Guru & Admin ]
                               │
                        Port 80 / 443
                               ▼
                        [ NGINX Server ]
                        │              │
             Rute: / ───┘              └─── Rute: /api/
                 │                                │
                 ▼                                ▼
       [ Static Files: dist/ ]         [ PM2: Backend Go ]
       (Immutable /assets/ &           (Port 8080 - Gin API +
        no-cache sw.js/index)           Persistent Chrome Pool)
                                          │       │
                         ┌────────────────┘       └──────────────┐
                         ▼                                       ▼
              [ Redis Server: 6379 ]                  [ PostgreSQL: 5432 ]
            (Cache, Lock & Auth Ver.)                  (Database Utama)
```

---

## Tahap 1: Pembaruan Server & Dependensi Dasar

Masuk ke server Linux Anda via SSH, kemudian jalankan pembaruan paket:

```bash
sudo apt update && sudo apt upgrade -y
sudo apt install -y curl wget git build-essential software-properties-common ca-certificates lsb-release ufw
```

---

## Tahap 2: Instalasi & Konfigurasi Redis

Sistem Rapor SMK menggunakan Redis untuk in-memory caching data dashboard, kalkulasi nilai, dan menjaga konkurensi saat banyak guru menginput nilai secara bersamaan.

1. **Pasang paket Redis Server**:
   ```bash
   sudo apt install -y redis-server
   ```

2. **Atur pengawasan Systemd pada Redis**:
   Buka berkas konfigurasi Redis:
   ```bash
   sudo nano /etc/redis/redis.conf
   ```
   Cari baris berikut:
   ```text
   supervised no
   ```
   Ubah menjadi:
   ```text
   supervised systemd
   ```
   *(Opsional: Jika ingin memberi kata sandi, temukan `# requirepass foobared` dan ubah menjadi `requirepass KataSandiRedisKuat`).*

3. **Aktifkan dan Nyalakan Layanan Redis**:
   ```bash
   sudo systemctl restart redis-server
   sudo systemctl enable redis-server
   ```

4. **Uji Koneksi Redis**:
   ```bash
   redis-cli ping
   ```
   *Jika membalas `PONG`, Redis telah aktif dan siap digunakan.*

---

## Tahap 3: Instalasi & Konfigurasi PostgreSQL

1. **Pasang PostgreSQL**:
   ```bash
   sudo apt install -y postgresql postgresql-contrib
   sudo systemctl start postgresql
   sudo systemctl enable postgresql
   ```

2. **Buat Database dan User**:
   Masuk ke command line PostgreSQL:
   ```bash
   sudo -u postgres psql
   ```
   Jalankan query SQL berikut (ganti kata sandi `rapor_rahasia_123` dengan kata sandi pilihan Anda):
   ```sql
   CREATE DATABASE rapor_smk;
   CREATE USER rapor_user WITH ENCRYPTED PASSWORD 'rapor_rahasia_123';
   GRANT ALL PRIVILEGES ON DATABASE rapor_smk TO rapor_user;
   ALTER DATABASE rapor_smk OWNER TO rapor_user;
   \c rapor_smk
   GRANT ALL ON SCHEMA public TO rapor_user;
   \q
   ```

---

## Tahap 4: Instalasi Chromium Headless (Render Cetak PDF)

Dokumen Rapor resmi dicetak ke PDF berkualitas tinggi menggunakan Headless Chromium. Pasang Chromium dan paket font standar:

```bash
# Pasang paket Chromium dan font pelengkap
sudo apt install -y chromium-browser fontconfig fonts-dejavu-core fonts-noto-cjk

# Buat symlink agar executable dapat dideteksi secara global oleh Go
sudo ln -sf /usr/bin/chromium-browser /usr/bin/google-chrome
```

---

## Tahap 5: Instalasi Golang, Node.js, dan PM2

### 1. Pasang Go (v1.22 atau lebih baru)
```bash
wget https://go.dev/dl/go1.23.2.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.23.2.linux-amd64.tar.gz
rm go1.23.2.linux-amd64.tar.gz

# Tambahkan ke variabel PATH
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee -a /etc/profile
source /etc/profile
go version
```

### 2. Pasang Node.js (v20 LTS atau lebih baru) & PM2
```bash
# Pasang Node.js repository NodeSource
curl -fsSL https://deb.nodesource.com/setup_20.x | sudo -E bash -
sudo apt install -y nodejs

# Pasang PM2 secara global
sudo npm install -g pm2

# Verifikasi versi
node -v
npm -v
pm2 -v
```

---

## Tahap 6: Clone Repository & Konfigurasi Environment (.env)

1. **Clone repository ke folder web**:
   ```bash
   sudo mkdir -p /var/www
   cd /var/www
   sudo git clone https://github.com/ferdiannada/mid-rapor-smk.git rapor-smk
   sudo chown -R $USER:$USER /var/www/rapor-smk
   cd /var/www/rapor-smk
   ```

2. **Buat file `.env` untuk backend**:
   ```bash
   cp .env.example backend/.env
   nano backend/.env
   ```

3. **Sesuaikan variabel pada `backend/.env`**:
   ```ini
   APP_ENV=production
   PORT=8080

   # Database PostgreSQL
   DB_HOST=localhost
   DB_PORT=5432
   DB_USER=rapor_user
   DB_PASSWORD=rapor_rahasia_123
   DB_NAME=rapor_smk
   DB_SSLMODE=disable

   # Cache Redis
   REDIS_HOST=localhost:6379
   REDIS_PASSWORD=
   REDIS_DB=0

   # Keamanan Token JWT (Ganti minimal 32 karakter unik)
   JWT_SECRET=super-secret-rapor-smk-key-change-this-in-production-2026
   JWT_EXPIRY_HOURS=24

   # Domain / IP yang diizinkan CORS
   ALLOWED_ORIGINS=http://localhost:3000,http://IP_SERVER_ANDA,https://domainsekolah.sch.id

   # Konfigurasi Dapodik (Opsional: dapat disetel via Web UI /settings/dapodik)
   DAPODIK_HOST=localhost
   DAPODIK_PORT=5774
   DAPODIK_TOKEN=
   DAPODIK_NPSN=20108921
   ```

---

## Tahap 7: Build Backend & Eksekusi Migrasi Database

1. **Unduh dependensi Go dan kompilasi binary**:
   ```bash
   cd /var/www/rapor-smk/backend
   go mod download
   
   # Buat direktori output
   mkdir -p bin

   # Kompilasi migrate runner dan server utama
   go build -ldflags="-w -s" -o bin/migrate ./cmd/migrate/main.go
   go build -ldflags="-w -s" -o bin/server ./cmd/server/main.go
   ```

2. **Jalankan migrasi skema tabel database**:
   ```bash
   ./bin/migrate -dir=up
   ```
   *Pesan konfirmasi yang berhasil: `Migration up applied successfully`.*

---

## Tahap 8: Build Frontend

Kompilasi source code React dan Tailwind CSS menjadi bundel statis:

```bash
cd /var/www/rapor-smk/frontend
npm install
npm run build
```
*Hasil build akan tersimpan di `/var/www/rapor-smk/frontend/dist/`.*

---

## Tahap 9: Menjalankan Backend Menggunakan PM2

Proyek ini telah dilengkapi dengan berkas [ecosystem.config.cjs](file:///var/www/rapor-smk/ecosystem.config.cjs) di root repository untuk mengelola proses **Backend Go** dengan graceful shutdown (`kill_timeout: 20000`) untuk HTTP server dan Chrome CDP pool. Frontend hasil build (`frontend/dist`) dilayani langsung oleh Nginx tanpa membutuhkan `vite preview`.

1. **Kembali ke root direktori proyek**:
   ```bash
   cd /var/www/rapor-smk
   ```

2. **Jalankan backend dengan PM2**:
   ```bash
   pm2 start ecosystem.config.cjs
   ```

3. **Periksa status proses**:
   ```bash
   pm2 status
   ```
   *Tampilan yang diharapkan:*
   ```text
   ┌────┬───────────────────┬──────────┬──────┬───────────┬──────────┐
   │ id │ name              │ mode     │ ↺    │ status    │ cpu      │
   ├────┼───────────────────┼──────────┼──────┼───────────┼──────────┤
   │ 0  │ rapor-smk-backend │ fork     │ 0    │ online    │ 0%       │
   └────┴───────────────────┴──────────┴──────┴───────────┴──────────┘
   ```

4. **Lihat log aplikasi untuk memastikan koneksi database & Redis berhasil**:
   ```bash
   pm2 logs rapor-smk-backend
   ```
   *(Tekan `Ctrl + C` untuk keluar dari tampilan log live).*

5. **Simpan proses agar otomatis berjalan saat server reboot**:
   ```bash
   pm2 save
   pm2 startup
   ```
   *(Jalankan perintah yang dicetak oleh `pm2 startup` di terminal Anda).*

---

## Tahap 10: Konfigurasi Nginx (Static Frontend + API Reverse Proxy)

Nginx bertindak sebagai gerbang utama (port 80/443) yang melayani file statis SPA dari `/var/www/rapor-smk/frontend/dist` secara langsung dan meneruskan permintaan `/api/` ke backend Go (port 8080), termasuk dukungan streaming tanpa buffering untuk unduhan PDF/ZIP/CSV.

1. **Pasang Nginx**:
   ```bash
   sudo apt install -y nginx
   ```

2. **Buat file konfigurasi virtual host**:
   ```bash
   sudo nano /etc/nginx/sites-available/rapor-smk
   ```

3. **Salin konfigurasi berikut**:
   ```nginx
   upstream backend_cluster {
       server 127.0.0.1:8080;
       keepalive 64;
   }

   server {
       listen 80;
       server_name _ ; # Ganti dengan domain Anda jika ada, contoh: rapor.smk.sch.id

       root /var/www/rapor-smk/frontend/dist;
       index index.html;

       client_max_body_size 50M;

       # Kompresi Gzip
       gzip on;
       gzip_vary on;
       gzip_min_length 1024;
       gzip_proxied expired no-cache no-store private auth;
       gzip_types text/plain text/css text/xml text/javascript application/x-javascript application/xml application/javascript application/json;
       gzip_disable "MSIE [1-6]\.";

       # 1. Aset statis ber-hash (immutable 1 tahun)
       location /assets/ {
           expires 1y;
           add_header Cache-Control "public, no-transform, immutable";
       }

       # 2. Shell HTML, Service Worker, & Manifest tidak boleh di-cache lama agar update PWA segera aktif
       location ~ ^/(index\.html|sw\.js|registerSW\.js|manifest\.webmanifest)$ {
           add_header Cache-Control "no-cache, no-store, must-revalidate";
           add_header Pragma "no-cache";
           add_header Expires "0";
       }

       # 3. Streaming PDF, batch ZIP, & ekspor CSV: matikan proxy_buffering agar data langsung mengalir
       location ~ ^/api/v1/(pkl/)?(reports/.*(zip|pdf)|export-certificate-data)$ {
           proxy_pass http://backend_cluster;
           proxy_http_version 1.1;
           proxy_set_header Connection "";
           proxy_set_header Host $host;
           proxy_set_header X-Real-IP $remote_addr;
           proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
           proxy_set_header X-Forwarded-Proto $scheme;

           proxy_buffering off;
           gzip off;
           proxy_connect_timeout 60s;
           proxy_read_timeout 300s;
           proxy_send_timeout 300s;
       }

       # 4. API Reverse Proxy ke Backend Go
       location /api/ {
           proxy_pass http://backend_cluster/api/;
           proxy_http_version 1.1;
           proxy_set_header Connection "";
           proxy_set_header Host $host;
           proxy_set_header X-Real-IP $remote_addr;
           proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
           proxy_set_header X-Forwarded-Proto $scheme;

           proxy_buffering on;
           proxy_buffer_size 128k;
           proxy_buffers 8 128k;
           proxy_busy_buffers_size 256k;
           proxy_connect_timeout 60s;
           proxy_read_timeout 180s;
           proxy_send_timeout 180s;
       }

       # 5. SPA Fallback (jangan cache index.html lintas deployment)
       location / {
           add_header Cache-Control "no-cache, must-revalidate";
           try_files $uri $uri/ /index.html;
       }
   }
   ```

4. **Aktifkan konfigurasi Nginx dan reload**:
   ```bash
   sudo ln -sf /etc/nginx/sites-available/rapor-smk /etc/nginx/sites-enabled/
   sudo rm -f /etc/nginx/sites-enabled/default
   sudo nginx -t
   sudo systemctl reload nginx
   ```

---

## Tahap 11: Firewall & SSL (Opsional)

1. **Konfigurasi Firewall (UFW)**:
   ```bash
   sudo ufw allow OpenSSH
   sudo ufw allow 'Nginx Full'
   sudo ufw enable
   ```

2. **Pasang Sertifikat SSL Gratis (Let's Encrypt / Certbot)**:
   *(Jika server menggunakan domain resmi ber-DNS publik)*:
   ```bash
   sudo apt install -y certbot python3-certbot-nginx
   sudo certbot --nginx -d domainsekolah.sch.id
   ```

---

## Verifikasi Sistem & Kredensial Login Bawaan

1. Akses alamat server di browser:
   *   URL: `http://IP_SERVER_ANDA` atau `https://domainsekolah.sch.id`
   *   Tes endpoint kesehatan API: `http://IP_SERVER_ANDA/api/v1/health`

2. **Akun Login Bawaan (Default)**:
   | Peran | Username / NIP / Email | Kata Sandi | Keterangan |
   |---|---|---|---|
   | **Administrator** | `admin` *(atau `admin@smk.sch.id`)* | `admin123` | Akses penuh profil sekolah, master data & Dapodik |
   | **Guru Mapel** | NIP Guru | `guru1234` | Dibuat saat data guru disinkronkan dari Dapodik |
   | **Wali Kelas** | NIP Guru Wali | `guru1234` | Dibuat saat data penugasan wali disinkronkan |

---

## Prosedur Pembaruan Kode (Update / Git Pull)

Ketika Anda melakukan perubahan kode di repository GitHub, perbarui server dengan langkah singkat berikut:

```bash
cd /var/www/rapor-smk

# 1. Tarik pembaruan kode
git pull origin main

# 2. Build ulang frontend jika ada perubahan UI
cd frontend && npm install && npm run build && cd ..

# 3. Build ulang binary Go dan jalankan migrasi baru jika ada
cd backend
go build -ldflags="-w -s" -o bin/migrate ./cmd/migrate/main.go
go build -ldflags="-w -s" -o bin/server ./cmd/server/main.go
./bin/migrate -dir=up
cd ..

# 4. Restart backend di PM2 (frontend statis otomatis terbarui dari folder dist/)
pm2 restart rapor-smk-backend
```
