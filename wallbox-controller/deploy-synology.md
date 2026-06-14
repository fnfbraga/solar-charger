# Deploying to Synology NAS using Docker

This guide explains how to build, deploy, and run the **Smart Solar EV Wallbox Controller** on a Synology NAS using **Container Manager** (the modern Docker interface on DSM 7.2+) or the command line.

---

## Prerequisites

1. **Docker / Container Manager** installed on your Synology NAS (available via the Package Center).
2. **Docker** installed on your local development machine (Mac).
3. A shared folder on your NAS for storage, e.g., `/volume1/docker/wallbox-controller`.

---

## Deployment Strategy: Local Build vs. On-NAS Build

You have two main methods to deploy the application. **Method A (Local Build & Import)** is highly recommended as it compiles the Go application on your Mac, avoiding compiler CPU/RAM overhead on the NAS.

### Method A: Build locally on Mac & Import to NAS (Recommended)

This approach avoids copying the entire Go source code to the NAS and compiling it there, which can consume significant CPU and RAM.

#### Step 1: Build the Image for the NAS Architecture
Most Synology NAS units use x86_64 processors. Build the image specifically for the `linux/amd64` platform:
```bash
docker build --platform linux/amd64 -t wallbox-controller:latest .
```
*(Note: If your Synology NAS uses an ARM processor, e.g., DS118, DS223, use `--platform linux/arm64` instead).*

#### Step 2: Export the Image to a Tarball
Save the built image into a `.tar` archive:
```bash
docker save -o wallbox-controller.tar wallbox-controller:latest
```

#### Step 3: Copy Files to the Synology NAS
1. Open **File Station** on DSM.
2. Go to the `docker` shared folder and create a directory named `wallbox-controller`.
3. Inside `wallbox-controller`, create a folder named `data` (this will hold your session tokens, history, and config).
4. Upload `wallbox-controller.tar` and your `.env` configuration file to `/volume1/docker/wallbox-controller`.

#### Step 4: Import the Image in Container Manager
1. Open **Container Manager** on the Synology DSM web interface.
2. Navigate to the **Image** tab on the left menu.
3. Click the **Add** dropdown at the top and select **Add from file**.
4. Choose **Upload from Synology NAS**, select the uploaded `wallbox-controller.tar` file, and click **Apply**.
5. Wait for the import process to complete. You will see `wallbox-controller:latest` in your image list.

#### Step 5: Create and Run the Container
You can run the container using either the Container Manager GUI or a local Compose project:

##### Option 1: Via Container Manager "Project" (GUI Compose)
1. Go to the **Project** tab in Container Manager.
2. Click **Create**.
3. Configure the project:
   - **Project name**: `wallbox-controller`
   - **Path**: Choose `/docker/wallbox-controller`.
   - **Source**: Select **Create docker-compose.yml**.
4. Paste the following configuration into the editor:
   ```yaml
   services:
     wallbox-controller:
       image: wallbox-controller:latest
       container_name: wallbox-controller
       restart: unless-stopped
       ports:
         - "8080:8080"
       volumes:
         - ./data:/app/data
       env_file:
         - .env
       environment:
         - DATA_DIR=/app/data
         # Set your timezone to ensure weather updates and scheduling match local time
         - TZ=Europe/Zurich
   ```
5. Click **Next**, proceed through the steps, and click **Done**. Container Manager will automatically launch the project.

##### Option 2: Via SSH (Command Line)
If you prefer SSH:
1. SSH into your Synology NAS: `ssh admin@<nas-ip>`.
2. Navigate to the project folder: `cd /volume1/docker/wallbox-controller`.
3. Create the `docker-compose.yml` file using the configuration above (with the `image: wallbox-controller:latest` property).
4. Run the project:
   ```bash
   sudo docker compose up -d
   ```

---

### Method B: Build directly on the Synology NAS

Use this approach if you want the NAS to compile the binary and build the container from scratch.

#### Step 1: Copy Source Files to NAS
Upload the following files and folders from your project directory to `/volume1/docker/wallbox-controller` on the NAS:
- `Dockerfile`
- `docker-compose.yml`
- `go.mod`
- `go.sum`
- `.dockerignore`
- `.env`
- All Go files (`*.go`)

Create the `data` directory: `/volume1/docker/wallbox-controller/data`.

#### Step 2: Build and Launch using Container Manager
1. Open **Container Manager** on DSM.
2. Go to the **Project** tab and click **Create**.
3. Configure the project:
   - **Project name**: `wallbox-controller`
   - **Path**: Choose `/docker/wallbox-controller`.
   - **Source**: Select **Use existing docker-compose.yml** (since you uploaded it).
4. Click **Next** and check the parsed YAML. The default `docker-compose.yml` references `build: .` which Container Manager will execute locally on the NAS.
5. Click **Done** to start the build and runtime sequence.

---

## Configuration & Customization

### Timezone Sync (`TZ`)
For solar schedules and weather integrations to coordinate accurately with your local timeline, configure the timezone:
- **Recommended**: In your `docker-compose.yml` (or `.env`), set the `TZ` environment variable (e.g. `TZ=Europe/Zurich`).
- **Alternative**: You can mount the host's `/etc/localtime` as a read-only volume:
  ```yaml
  volumes:
    - /etc/localtime:/etc/localtime:ro
  ```
  *Note: Container Manager GUI sometimes restricts system folder mounting, making the `TZ` environment variable approach cleaner and more portable.*

### File Permissions
If the container fails to write files like `history.json`, `telegram_config.json`, or `solarweb_cookies.json`, ensure the mapped directory on the NAS is writable by the container:
```bash
sudo chmod -R 777 /volume1/docker/wallbox-controller/data
```
*(Or modify permissions in File Station: right-click `data` -> Properties -> Permission, and give Write permission to the appropriate system/docker group).*

### Accessing the Web Dashboard
Once the container starts, open your browser and navigate to:
```
http://<nas-ip>:8080
```
Replace `<nas-ip>` with the local IP address of your Synology NAS.
