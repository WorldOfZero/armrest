# Android TV Remote protocol v2: the fields that atvremote uses

Source: `polo.proto` and `remotemessage.proto` of androidtvremote2 (tronikos), fetched from the `main` branch on 2026-12-27. The behavior (handshake answers, IME counters, pairing secret) follows `remote.py` and `pairing.py` of the same library. All field numbers below are copied from those files. None of them is from memory.

## Framing

Each message is a varint length, then the protobuf bytes. Both ports use TLS. The client presents a self-signed RSA certificate. The client does not verify the certificate of the device.

## Pairing, port 6467 (polo.proto, proto2)

| Message | Field | Number | Type |
|---|---|---|---|
| OuterMessage | protocol_version (we send 2) | 1 | uint32, required |
| | status (200 OK, 400 error, 401 bad configuration, 402 bad secret) | 2 | enum, required |
| | pairing_request | 10 | PairingRequest |
| | pairing_request_ack | 11 | PairingRequestAck |
| | options | 20 | Options |
| | configuration | 30 | Configuration |
| | configuration_ack | 31 | empty |
| | secret | 40 | Secret |
| | secret_ack | 41 | SecretAck |
| PairingRequest | service_name ("atvremote") | 1 | string, required |
| | client_name | 2 | string |
| PairingRequestAck | server_name | 1 | string |
| Options | input_encodings | 1 | repeated Encoding |
| | output_encodings | 2 | repeated Encoding |
| | preferred_role (1 = INPUT) | 3 | enum |
| Options.Encoding | type (3 = HEXADECIMAL) | 1 | enum, required |
| | symbol_length (6) | 2 | uint32, required |
| Configuration | encoding | 1 | Encoding, required |
| | client_role (1 = INPUT) | 2 | enum, required |
| Secret, SecretAck | secret | 1 | bytes, required |

Steps: pairing_request → ack; options → options; configuration → configuration_ack; the device shows the code; secret → secret_ack.

Secret: SHA-256 over client modulus, client exponent, server modulus, server exponent (big-endian, no leading zeros), then the code bytes after the first byte. The first hash byte must equal the first code byte.

## Remote, port 6466 (remotemessage.proto, proto3)

| Message | Field | Number |
|---|---|---|
| RemoteMessage | remote_configure | 1 |
| | remote_set_active | 2 |
| | remote_error | 3 |
| | remote_ping_request | 8 |
| | remote_ping_response | 9 |
| | remote_key_inject | 10 |
| | remote_ime_key_inject | 20 |
| | remote_ime_batch_edit | 21 |
| | remote_ime_show_request | 22 |
| | remote_start | 40 |
| | remote_set_volume_level | 50 |
| | remote_app_link_launch_request | 90 |
| RemoteConfigure | code1 (feature bits) | 1 |
| | device_info | 2 |
| RemoteDeviceInfo | model 1, vendor 2, unknown1 3, unknown2 4, package_name 5, app_version 6 | |
| RemoteSetActive | active (feature bits) | 1 |
| RemoteError | value 1, message 2 | |
| RemotePingRequest | val1 1, val2 2 | |
| RemotePingResponse | val1 1 | |
| RemoteKeyInject | key_code 1 (RemoteKeyCode), direction 2 | |
| RemoteDirection | UNKNOWN 0, START_LONG 1, END_LONG 2, SHORT 3 | |
| RemoteImeKeyInject | app_info 1, text_field_status 2 | |
| RemoteAppInfo | counter 1, int2 2, int3 3, int4 4 (string), int7 7, int8 8, label 10, app_package 12, int13 13 | |
| RemoteTextFieldStatus | counter_field 1, value 2, start 3, end 4, int5 5, label 6 | |
| RemoteImeShowRequest | remote_text_field_status 2 | |
| RemoteImeBatchEdit | ime_counter 1, field_counter 2, edit_info 3 (repeated) | |
| RemoteEditInfo | insert 1, text_field_status 2 (RemoteImeObject) | |
| RemoteImeObject | start 1, end 2, value 3 | |
| RemoteStart | started 1 | |
| RemoteSetVolumeLevel | unknown1 1, unknown2 2, player_model 3, unknown4 4, unknown5 5, volume_max 6, volume_level 7, volume_muted 8 | |
| RemoteAppLinkLaunchRequest | app_link 1 | |

Feature bits (remote.py): PING 1, KEY 2, IME 4, VOICE 8, POWER 32, VOLUME 64, APP_LINK 512. atvremote asks for all but VOICE (615).

Handshake: the device sends remote_configure; the client answers remote_configure with code1 = its features AND the device features, and device_info {unknown1 1, unknown2 "1", package_name "atvremote", app_version "1.0.0"}. The device sends remote_set_active; the client answers with active = its features. The device sends remote_start {started = screen on}; then the device is ready. The device sends a ping every 5 s; the client answers with val1.

Key codes: `keycodes.go`, copied from enum RemoteKeyCode (the Android KeyEvent numbers).

## Not verified on a real device

- The full set of messages works against a Shield: not tested here.
- KEYCODE_WAKEUP (224) and KEYCODE_SLEEP (223) through key inject turn the Shield on and off.
- The IME batch edit replaces the whole field text. androidtvremote2 describes it as an insert at the cursor. Its cursor uses Python string length (code points); atvremote uses UTF-16 units. They differ only for characters outside the BMP.
- An empty SetText clears the field.
- remote_ime_show_request means that a text field has the focus. A change of app (remote_ime_key_inject with a new package) clears it. The device may report the end of focus in another way.
- remote_set_volume_level reports the volume that the Shield controls. With CEC volume control of the soundbar, the numbers may not be useful.
