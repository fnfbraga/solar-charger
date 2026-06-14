# Smart Solar EV Wallbox Controller

A smart charging manager that optimizes electric vehicle (EV) charging based on
real-time solar surplus (Fronius Solar.web), weather forecasts (Open-Meteo),
and manual controls via a local web dashboard and a Telegram Bot.

---

## Table of Contents

1. [Overview](#overview)
2. [Features](#features)
3. [Prerequisites & Setup](#prerequisites--setup)
   - [Tuya Developer Portal Setup](#1-tuya-developer-portal-setup)
   - [Fronius Solar.web Integration](#2-fronius-solarweb-integration)
   - [Telegram Bot Configuration](#3-telegram-bot-configuration)
   - [Geographic Coordinates](#4-geographic-coordinates)
4. [Installation & Running](#installation--running)
5. [Environment Variables (`.env`)](#environment-variables-env)
6. [System Architecture & Core Logic](#system-architecture--core-logic)
   - [Virtual Card Swipe Start Sequence](#virtual-card-swipe-start-sequence)
   - [Dynamic Amperage Adjustment](#dynamic-amperage-adjustment)
   - [Secure Stopping Sequence](#secure-stopping-sequence)
7. [Testing Scripts](#testing-scripts)

---

## Overview

Most budget EV wallboxes (such as Abinia and other Tuya-based OEM chargers)
require a physical RFID card swipe to start or stop charging. This makes
standard automation via smart switches or simple commands fail, as the charger
remains unauthorized or stuck in an idle/active state.

This Go application solves that by using **Tuya's Thing Shadow API** to
simulate virtual card swipes (`RFID=false`), enabling complete programmatic
starting, stopping, and dynamic current adjustment based on solar surplus.

---

## Features

- ☀️ **Smart Solar Mode**: Tracks Fronius Solar.web production versus home
  load, dynamically adjusting EV charging limit (from 6 A to 16 A) to match
  available surplus.
- ☁️ **Weather Awareness**: Integrates Open-Meteo forecasts to estimate
  upcoming solar windows. If weather is cloudy or day is ending, the system
  optimizes charging thresholds.
- 📱 **Telegram Bot Integration**:
  - Live status notifications (e.g. when vehicle connects or charging adjusts).
  - Quick action buttons to switch between **Smart Solar** and **Manual Mode**.
- 💻 **Web Dashboard**: Modern, lightweight HTML/HTMX dashboard for monitoring
  voltage, current, power draw, and logs.
- 🔒 **Unified Stop Mechanism**: Checks current device power and state before
  issuing a stop command, eliminating the risk of starting a session
  accidentally due to toggle behavior.

---

## Prerequisites & Setup

### 1. Tuya Developer Portal Setup

To communicate with your Tuya Wallbox, you must create a developer account:

1. Register on the [Tuya IoT Platform](https://iot.tuya.com/).
2. Create a **Cloud Project** and link your Tuya Smart/SmartLife App account
   (under **Devices** -> **Link Tuya App Account**).
3. Under your project **Overview**, find your **Access ID (Client ID)** and
   **Access Secret (Client Secret)**.
4. Locate your wallbox **Device ID** under the linked devices tab.
5. In your project's **Service API** tab, ensure you authorize the following
   APIs:
   - **Device Control** (for basic commands)
   - **Thing Shadow** (critical for sending virtual card swipes / RFID values)

### 2. Fronius Solar.web Integration

This application scrapes real-time metrics directly from Fronius Solar.web:

1. Provide your Fronius Solar.web login credentials.
2. The app automatically performs a web login sequence, fetches your PV
   System ID, and caches cookies inside the cache file
   [solarweb_cookies.json](file:///Users/ffb/apps/personal/solar-charger/wallbox-controller/solarweb_cookies.json)
   to minimize login overhead.

### 3. Telegram Bot Configuration

To get notifications and remote controls:

1. Message the `@BotFather` on Telegram and send `/newbot`.
2. Save the generated **API Bot Token**.
3. Add the token to your `.env` file under `TELEGRAM_BOT_TOKEN`.
4. Run the app, find your bot on Telegram, and type `/start`. The bot will
   authorize your chat ID and persist it inside the configuration file
   [telegram_config.json](file:///Users/ffb/apps/personal/solar-charger/wallbox-controller/telegram_config.json).

### 4. Geographic Coordinates

Set your `LATITUDE` and `LONGITUDE` in the `.env` file. The Weather Client uses
these coordinates to retrieve free hourly cloud cover and shortwave radiation
metrics from Open-Meteo to calculate solar patience margins.

---

## Installation & Running

1. **Clone the repository**:

   ```bash
   git clone <repo-url>
   cd solar-charger/wallbox-controller
   ```

2. **Configure environment variables**:
   Create a `.env` file in the root directory (see the [Environment Variables](#environment-variables-env)
   section).

3. **Run the Go application**:

   ```bash
   go run .
   ```

   The dashboard will start on `http://localhost:8080` (or your configured
   `PORT`).

4. **Build the production binary**:

   ```bash
   go build -o wallbox-controller
   ./wallbox-controller
   ```

5. **Run with Docker (Recommended)**:

   To run the application inside a container with configuration, session cache, and history persisted:

   - **For Synology NAS users**:
     We have a dedicated, step-by-step guide for deploying to Synology DSM (both via Container Manager GUI and SSH) in [deploy-synology.md](file:///Users/ffb/apps/personal/solar-charger/wallbox-controller/deploy-synology.md).

   - **Option A: Docker Compose (Generic)**
     Build and start the container in the background:

     ```bash
     docker compose up --build -d
     ```

     This maps your configuration and caches to the local `./data` folder on the host.

   - **Option B: Manual Docker Run (Generic)**
     Build the image manually:
     
     ```bash
     docker build -t wallbox-controller .
     ```
     Run the container with local volumes and environmental credentials mounted:
     ```bash
     docker run -d \
       --name wallbox-controller \
       -p 8080:8080 \
       -v $(pwd)/data:/app/data \
       --env-file .env \
       -v /etc/localtime:/etc/localtime:ro \
       --restart unless-stopped \
       wallbox-controller
     ```

---

## Environment Variables (`.env`)

Create a `.env` file in the root directory with the following variables:

```env
# Tuya Developer API Credentials
ACCESS_ID=your_tuya_access_id
ACCESS_SECRET=your_tuya_access_secret
DEVICE_ID=your_wallbox_device_id
TUYA_ENDPOINT=https://openapi.tuyaeu.com   # Fallback: EU Region endpoint

# Fronius Solar.web Credentials
SOLARWEB_USER=your_solarweb_email@example.com
SOLARWEB_PASSWORD=your_solarweb_password

# Local Configuration
PORT=8080                                  # Port to run web dashboard
LATITUDE=47.10                             # Local latitude for weather
LONGITUDE=8.52                             # Local longitude for weather

# Telegram Notification Token
TELEGRAM_BOT_TOKEN=1234567890:ABCdefGhIJKlmNoPQRsTUVwxyZ
```

---

## System Architecture & Core Logic

### Virtual Card Swipe Start Sequence

When starting or resuming a charging session, standard commands are ignored
unless authorized. The controller initiates charging with a dual-step sequence:

1. **Command API**: Set the charger switch to ON, work mode to "charge_now", and
   configure the dynamic start amperage limit:

   ```go
   tuyaClient.SendMultipleCommands(map[string]interface{}{
       "switch":    true,
       "work_mode": "charge_now",
       "Set16A":    amps,
   })
   ```

2. **Shadow API**: Issue a virtual RFID card swipe 500ms later to authorize the
   session:

   ```go
   // RFID=false triggers the virtual swipe
   tuyaClient.SendShadowProperty("RFID", false)
   ```

### Dynamic Amperage Adjustment

While charging in Smart Solar Mode, the controller monitors real-time solar
surplus every 15 seconds. If surplus changes, it updates the wallbox limit on
the fly between 6 A and 16 A using:

```go
tuyaClient.SendCommand("Set16A", targetAmps)
```

If surplus dips, the controller monitors the situation. It requires 3
consecutive low readings (~45 seconds) before pausing, preventing rapid
start/stop wear on the vehicle's contactors.

### Secure Stopping Sequence

Tuya wallbox card swipes function as a state toggle. Sending a card swipe while
idle starts the charger, and sending a card swipe while active stops it. To
prevent bugs (like accidentally starting the charger when trying to stop it),
the system includes a unified `StopCharger()` method:

1. Fetches current real-time shadow properties.
2. Checks if `DeviceKw > 0.05` or state is `"charing"/"charging"` to verify if
   power is flowing.
3. Sends `switch=false` commands to both standard and shadow endpoints.
4. **Only** if the charger was verified to be actively charging, it sends
   `RFID=false` to trigger a swipe to gracefully end the active session. If
   it was already idle, the swipe is skipped.

---

## Testing Scripts

We have provided a standalone python testing script to test connection
properties and verify start/stop behaviors manually:

- **Check device state**:

  ```bash
  python3 test_start_stop.py status
  ```

- **Execute start sequence test**:

  ```bash
  python3 test_start_stop.py start
  ```

- **Execute stop sequence test**:

  ```bash
  python3 test_start_stop.py stop
  ```

- **Systematically test alternative stopping properties**:

  ```bash
  python3 test_start_stop.py test_stops
  ```
