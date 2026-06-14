#!/usr/bin/env python3
"""
Tuya Card Swipe Finder v2
Tries additional API endpoints, formats, and raw DP approaches.
"""

import hashlib
import hmac
import json
import time
import requests

import os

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

def api_put(path, body):
    token = _get_token()
    body_str = json.dumps(body)
    headers = _sign("PUT", path, body=body_str, token=token)
    resp = requests.put(f"{BASE_URL}{path}", headers=headers, data=body_str)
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

def is_charging():
    props = get_device_state()
    ds = props.get("DeviceState", "")
    kw = props.get("DeviceKw", 0)
    charging = ds in ("charing", "charging") or (isinstance(kw, (int, float)) and kw > 5)
    print(f"  → DeviceState={ds}, DeviceKw={kw}, Charging={charging}")
    return charging

def try_api(desc, method, path, body=None, wait=3.0):
    print(f"\n{'='*60}")
    print(f"TEST: {desc}")
    print(f"  {method} {path}")
    if body: print(f"  Body: {json.dumps(body)}")
    
    if method == "GET":
        result = api_get(path)
    elif method == "POST":
        result = api_post(path, body)
    elif method == "PUT":
        result = api_put(path, body)
    else:
        print(f"  ❌ Unknown method")
        return False
    
    success = result.get("success", False)
    print(f"  Response: success={success}, code={result.get('code')}, msg={result.get('msg', '')}")
    
    if result.get("result") is not None:
        res = result["result"]
        if isinstance(res, (dict, list)):
            print(f"  Result: {json.dumps(res, indent=2)[:500]}")
        else:
            print(f"  Result: {res}")
    
    if not success:
        return False
    
    if wait > 0:
        print(f"  ✅ Accepted! Checking after {wait}s...")
        time.sleep(wait)
        if is_charging():
            print(f"  🎉🎉🎉 SUCCESS!")
            return True
        print(f"  ⏳ Accepted but not charging yet")
    return False

def main():
    print("=" * 60)
    print("TUYA CARD SWIPE FINDER v2")
    print("=" * 60)

    # ===== PHASE 1: Discovery - find all available APIs and functions =====
    print("\n\n### PHASE 1: API DISCOVERY ###")

    # Check device functions (might show more than specification)
    try_api("Device functions list",
            "GET", f"/v1.0/devices/{DEVICE_ID}/functions", wait=0)
    
    # Check IoT device model (full DP model)
    try_api("IoT device model",
            "GET", f"/v1.0/iot-03/devices/{DEVICE_ID}/model", wait=0)
    
    # Check device status
    try_api("Device status",
            "GET", f"/v1.0/devices/{DEVICE_ID}/status", wait=0)

    # Check device detail (might show sub-devices or gateway)
    try_api("Device detail",
            "GET", f"/v1.0/devices/{DEVICE_ID}", wait=0)
    
    # ===== PHASE 2: Alternative command formats =====
    print("\n\n### PHASE 2: ALTERNATIVE COMMAND FORMATS ###")
    
    std_path = f"/v1.0/devices/{DEVICE_ID}/commands"
    iot_path = f"/v1.0/iot-03/devices/{DEVICE_ID}/commands"
    
    # Ensure switch is on first
    api_post(std_path, {"commands": [{"code": "switch", "value": True}]})
    time.sleep(1)
    
    # Try raw DP format with dp_id as string key
    try_api("Raw DP: dp123=false (RFID off)", iot_path,
            {"commands": [{"code": "123", "value": False}]})
    
    try_api("Raw DP: dp123=true (RFID on)", iot_path,
            {"commands": [{"code": "123", "value": True}]})
    
    try_api("Raw DP: dp124=StartCharge", iot_path,
            {"commands": [{"code": "124", "value": "StartCharge"}]})
    
    try_api("Raw DP: dp122=true (IDVerification)", iot_path,
            {"commands": [{"code": "122", "value": True}]})
    
    # Try with "dps" format instead of "commands"
    try_api("DPS format: dp123=false", 
            "POST", iot_path,
            {"dps": {"123": False}})
    
    try_api("DPS format: dp123=true",
            "POST", iot_path,
            {"dps": {"123": True}})
    
    try_api("DPS format: dp124=StartCharge",
            "POST", iot_path,
            {"dps": {"124": "StartCharge"}})

    # ===== PHASE 3: v2.0 Thing model APIs =====
    print("\n\n### PHASE 3: v2.0 THING MODEL APIs ###")
    
    # Shadow properties with dict format (not array)
    try_api("Shadow dict: RFID=false",
            "POST", f"/v2.0/cloud/thing/{DEVICE_ID}/shadow/properties/issue",
            {"properties": {"RFID": False}})
    
    try_api("Shadow dict: RFID=true",
            "POST", f"/v2.0/cloud/thing/{DEVICE_ID}/shadow/properties/issue",
            {"properties": {"RFID": True}})
    
    # Thing actions endpoint
    try_api("Thing action: RFID=false",
            "POST", f"/v2.0/cloud/thing/{DEVICE_ID}/actions",
            {"action_code": "RFID", "input_params": {"value": False}})
    
    try_api("Thing action: switch_start",
            "POST", f"/v2.0/cloud/thing/{DEVICE_ID}/actions",
            {"action_code": "switch", "input_params": {"value": True}})

    # ===== PHASE 4: Standard API with switch toggling =====
    print("\n\n### PHASE 4: SWITCH CYCLING (reset + restart) ###")
    
    # Maybe the charger needs a switch off→on cycle to reset the card swipe state
    print("\n--- Cycling switch off→on with work_mode ---")
    api_post(std_path, {"commands": [{"code": "switch", "value": False}]})
    time.sleep(3)
    
    # Now turn on with work_mode
    if try_api("Switch cycle: off→on + charge_now",
               "POST", std_path,
               {"commands": [
                   {"code": "switch", "value": True},
                   {"code": "work_mode", "value": "charge_now"},
               ]}, wait=5):
        return
    
    # Try switch off → on with RFID=false to skip card requirement
    api_post(std_path, {"commands": [{"code": "switch", "value": False}]})
    time.sleep(3)
    
    if try_api("Switch cycle + RFID=false: off→on",
               "POST", std_path,
               {"commands": [
                   {"code": "switch", "value": True},
                   {"code": "RFID", "value": False},
                   {"code": "work_mode", "value": "charge_now"},
               ]}, wait=5):
        return

    # ===== PHASE 5: PUT instead of POST =====
    print("\n\n### PHASE 5: PUT REQUESTS ###")
    
    try_api("PUT commands: RFID=false",
            "PUT", std_path,
            {"commands": [{"code": "switch", "value": True}, {"code": "RFID", "value": False}]})
    
    # ===== PHASE 6: All work_state enum transitions =====
    print("\n\n### PHASE 6: work_state transitions ###")
    
    for ws in ["charger_charging", "charger_insert", "charger_wait"]:
        try_api(f"Standard: work_state={ws}",
                "POST", std_path,
                {"commands": [{"code": "switch", "value": True}, {"code": "work_state", "value": ws}]})

    # ===== PHASE 7: ChargingOperation all possible values =====
    print("\n\n### PHASE 7: More ChargingOperation values ###")
    
    for val in ["WaitOperation", "ChargeStart", "Charging", "SwipeCard", 
                "swipe_card", "card_swipe", "authorize", "Authorize",
                "StartOperation", "Start", "operate", "Operation"]:
        r = api_post(std_path, {"commands": [
            {"code": "switch", "value": True},
            {"code": "ChargingOperation", "value": val}
        ]})
        s = r.get("success", False)
        if s:
            print(f"  ChargingOperation={val}: ✅ accepted")
            time.sleep(3)
            if is_charging():
                print(f"  🎉🎉🎉 ChargingOperation={val} WORKS!")
                return
        # Don't print rejected ones to reduce noise

    print("\n" + "=" * 60)
    print("❌ All tests completed. Check the discovery results above")
    print("for any clues about available APIs.")
    print("=" * 60)

if __name__ == "__main__":
    main()
