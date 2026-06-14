#!/usr/bin/env python3
import hashlib
import hmac
import json
import time
import sys
import os
import requests

# Load .env file manually
env_vars = {}
try:
    with open(".env", "r") as f:
        for line in f:
            line = line.strip()
            if not line or line.startswith("#"):
                continue
            parts = line.split("=", 1)
            if len(parts) == 2:
                env_vars[parts[0].strip()] = parts[1].strip()
except Exception as e:
    print(f"Warning loading .env: {e}")

ACCESS_ID = env_vars.get("ACCESS_ID", os.environ.get("ACCESS_ID"))
ACCESS_SECRET = env_vars.get("ACCESS_SECRET", os.environ.get("ACCESS_SECRET"))
DEVICE_ID = env_vars.get("DEVICE_ID", os.environ.get("DEVICE_ID"))
BASE_URL = env_vars.get("TUYA_ENDPOINT", os.environ.get("TUYA_ENDPOINT", "https://openapi.tuyaeu.com"))

if not ACCESS_ID or not ACCESS_SECRET or not DEVICE_ID:
    print("Error: ACCESS_ID, ACCESS_SECRET, and DEVICE_ID must be set in .env or environment")
    sys.exit(1)

_token_cache = {"token": None, "expires": 0}

def _sign(method, path, body="", token=""):
    t = str(int(time.time() * 1000))
    content_hash = hashlib.sha256(body.encode()).hexdigest()
    string_to_sign = f"{method}\n{content_hash}\n\n{path}"
    sign_str = ACCESS_ID + token + t + string_to_sign
    sign = hmac.new(ACCESS_SECRET.encode(), sign_str.encode(), hashlib.sha256).hexdigest().upper()
    return {
        "client_id": ACCESS_ID, "sign": sign, "t": t,
        "sign_method": "HMAC-SHA256", "access_token": token,
        "Content-Type": "application/json",
    }

def _get_token():
    now = time.time()
    if _token_cache["token"] and now < _token_cache["expires"]:
        return _token_cache["token"]
    path = "/v1.0/token?grant_type=1"
    headers = _sign("GET", path)
    resp = requests.get(f"{BASE_URL}{path}", headers=headers)
    data = resp.json()
    if not data.get("success"):
        raise Exception(f"Token error: {data}")
    _token_cache["token"] = data["result"]["access_token"]
    _token_cache["expires"] = now + data["result"]["expire_time"] - 60
    return _token_cache["token"]

def api_get(path):
    token = _get_token()
    headers = _sign("GET", path, token=token)
    resp = requests.get(f"{BASE_URL}{path}", headers=headers)
    return resp.json()

def api_post(path, body):
    token = _get_token()
    body_str = json.dumps(body)
    headers = _sign("POST", path, body=body_str, token=token)
    resp = requests.post(f"{BASE_URL}{path}", headers=headers, data=body_str)
    return resp.json()

def get_device_state():
    path = f"/v2.0/cloud/thing/{DEVICE_ID}/shadow/properties"
    data = api_get(path)
    if not data.get("success"):
        return {}
    props = {}
    result = data.get("result", {})
    prop_list = result.get("properties", result) if isinstance(result, dict) else result
    if isinstance(prop_list, list):
        for p in prop_list:
            props[p.get("code", "")] = p.get("value")
    return props

def send_shadow(code, val):
    path = f"/v2.0/cloud/thing/{DEVICE_ID}/shadow/properties/issue"
    body = {"properties": {code: val}}
    return api_post(path, body)

def send_commands(cmds):
    path = f"/v1.0/devices/{DEVICE_ID}/commands"
    body = {"commands": [{"code": k, "value": v} for k, v in cmds.items()]}
    return api_post(path, body)

def print_status():
    path = f"/v2.0/cloud/thing/{DEVICE_ID}/shadow/properties"
    data = api_get(path)
    print(json.dumps(data, indent=2))
    props = {}
    result = data.get("result", {})
    prop_list = result.get("properties", result) if isinstance(result, dict) else result
    if isinstance(prop_list, list):
        for p in prop_list:
            props[p.get("code", "")] = p.get("value")
    return props

def test_start_sequence():
    print("\n" + "="*60)
    print("Testing START sequence...")
    print("="*60)
    
    # 1. Send commands switch=True, work_mode=charge_now, Set16A=16
    print("1. Sending standard commands (switch=True, work_mode=charge_now, Set16A=16)...")
    res1 = send_commands({"switch": True, "work_mode": "charge_now", "Set16A": 16})
    print(f"   Response: success={res1.get('success')}, code={res1.get('code')}, msg={res1.get('msg')}")
    
    # 2. Wait 500ms
    time.sleep(0.5)
    
    # 3. Send shadow property RFID=False (virtual swipe)
    print("2. Sending shadow property RFID=False (virtual card swipe)...")
    res2 = send_shadow("RFID", False)
    print(f"   Response: success={res2.get('success')}, code={res2.get('code')}, msg={res2.get('msg')}")
    
    print("Waiting 5 seconds for status update...")
    time.sleep(5)
    print_status()

def test_stop_sequence():
    print("\n" + "="*60)
    print("Testing STOP sequence...")
    print("="*60)
    
    # 1. Send switch=False command
    print("1. Sending standard command switch=False...")
    res1 = send_commands({"switch": False})
    print(f"   Response: success={res1.get('success')}, code={res1.get('code')}, msg={res1.get('msg')}")
    
    # 2. Wait 500ms
    time.sleep(0.5)
    
    # 3. Send shadow switch=False
    print("2. Sending shadow property switch=False...")
    res2 = send_shadow("switch", False)
    print(f"   Response: success={res2.get('success')}, code={res2.get('code')}, msg={res2.get('msg')}")
    
    # 4. Wait 500ms
    time.sleep(0.5)
    
    # 5. Send shadow RFID=True (lock verification)
    print("3. Sending shadow property RFID=True (re-locking card verification)...")
    res3 = send_shadow("RFID", True)
    print(f"   Response: success={res3.get('success')}, code={res3.get('code')}, msg={res3.get('msg')}")
    
    print("Waiting 5 seconds for status update...")
    time.sleep(5)
    print_status()

def test_stopping_methods():
    print("\n" + "="*60)
    print("SYSTEMATIC STOPPING METHOD TESTER")
    print("="*60)

    def verify_stopped():
        print("Checking status in 5 seconds...")
        time.sleep(5)
        props = print_status()
        state = props.get("DeviceState", "")
        kw = props.get("DeviceKw", 0)
        # Handle scaling if any
        if state not in ("charing", "charging") and kw == 0:
            print("🎉 SUCCESS: Charger is stopped!")
            return True
        print(f"❌ STILL CHARGING: State={state}, Kw={kw}")
        return False

    # Ensure it's currently charging before starting tests
    props = get_device_state()
    state = props.get("DeviceState", "")
    kw = props.get("DeviceKw", 0)
    if state not in ("charing", "charging") and kw == 0:
        print("Charger is not charging. Please run 'start' first to start charging.")
        return

    # Method 1: RFID=False (second card swipe)
    print("\n--- Testing Method 1: Send RFID=False (second card swipe) ---")
    send_shadow("RFID", False)
    if verify_stopped(): return

    # Method 2: RFID=True (our current lock command)
    print("\n--- Testing Method 2: Send RFID=True (lock verification) ---")
    send_shadow("RFID", True)
    if verify_stopped(): return

    # Method 3: switch=False + switch shadow=False
    print("\n--- Testing Method 3: switch=False (command) + switch=False (shadow) ---")
    send_commands({"switch": False})
    time.sleep(0.5)
    send_shadow("switch", False)
    if verify_stopped(): return

    # Method 4: switch=False + RFID=False (second swipe combined)
    print("\n--- Testing Method 4: switch=False + RFID=False ---")
    send_commands({"switch": False})
    time.sleep(0.5)
    send_shadow("RFID", False)
    if verify_stopped(): return

    # Method 5: ChargingOperation = WaitOperation
    print("\n--- Testing Method 5: ChargingOperation='WaitOperation' ---")
    send_shadow("ChargingOperation", "WaitOperation")
    if verify_stopped(): return

    # Method 6: ChargingOperation = Stop / StopCharge / StopOperation
    for val in ["Stop", "StopCharge", "StopOperation", "SwipeCard"]:
        print(f"\n--- Testing Method 6: ChargingOperation='{val}' ---")
        send_shadow("ChargingOperation", val)
        if verify_stopped(): return

    # Method 7: work_mode = charge_schedule
    print("\n--- Testing Method 7: work_mode='charge_schedule' ---")
    send_commands({"work_mode": "charge_schedule"})
    if verify_stopped(): return

    # Method 8: Set16A = 0
    print("\n--- Testing Method 8: Set16A=0 (limit amperage to 0) ---")
    send_shadow("Set16A", 0)
    if verify_stopped(): return

    print("\n============================================================")
    print("All stopping methods tested. None succeeded automatically.")
    print("Please check physical charger state or logs.")
    print("============================================================")

def print_spec():
    path = f"/v1.0/devices/{DEVICE_ID}/specifications"
    data = api_get(path)
    print(json.dumps(data, indent=2))

def main():
    if len(sys.argv) < 2:
        print("Usage:")
        print("  python3 test_start_stop.py start       - Execute the start sequence")
        print("  python3 test_start_stop.py stop        - Execute the full stop sequence")
        print("  python3 test_start_stop.py status      - Read device status")
        print("  python3 test_start_stop.py spec        - Read device specifications")
        print("  python3 test_start_stop.py test_stops  - Systematically test multiple stopping methods")
        sys.exit(1)
        
    action = sys.argv[1].lower()
    if action == "start":
        test_start_sequence()
    elif action == "stop":
        test_stop_sequence()
    elif action == "status":
        print_status()
    elif action == "spec":
        print_spec()
    elif action == "test_stops":
        test_stopping_methods()
    else:
        print(f"Unknown action: {action}")
        sys.exit(1)

if __name__ == "__main__":
    main()
