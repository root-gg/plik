# Webhook

Plik can tell another program when a file arrives: a chat, a script, an automation tool. It can also [wait for its answer](#wait-for-an-answer) before the file can be downloaded, for an antivirus for example.

```toml
WebhookURL      = "https://hooks.example.com/plik"
WebhookMetadata = true  # false: only the sentence and the link
```

Plik sends one `POST` request per file, once it has arrived. Files sent with [streaming](./streaming) make none, because Plik never stores them.

Set `PlikDomain` too, or the message has no links.

## Message

```json
{
  "event": "file.uploaded",
  "timestamp": "2027-01-05T10:05:25Z",
  "text": "beach.jpg (3.0 MB) from jane https://plik.example.com/#/?id=c6PzRvB1mJ8sUoGq",
  "message": "beach.jpg (3.0 MB) from jane https://plik.example.com/#/?id=c6PzRvB1mJ8sUoGq",
  "url": "https://plik.example.com/#/?id=c6PzRvB1mJ8sUoGq",
  "file": {
    "id": "Qd7rXk2WnB5tYsLa",
    "fileName": "beach.jpg",
    "fileSize": 2980000,
    "fileType": "image/jpeg",
    "status": "uploaded",
    "url": "https://plik.example.com/file/c6PzRvB1mJ8sUoGq/Qd7rXk2WnB5tYsLa/beach.jpg",
    "path": "/var/lib/plik/files/Qd/Qd7rXk2WnB5tYsLa"
  },
  "upload": {
    "id": "c6PzRvB1mJ8sUoGq",
    "user": "local:jane",
    "uploadIp": "203.0.113.7",
    "expireAt": "2027-02-04T10:05:20Z",
    "files": []
  },
  "owner": { "id": "local:jane", "login": "jane", "email": "jane@example.com" }
}
```

This example is shortened: `file`, `upload` and `owner` have all the fields of the [HTTP API](/reference/api).

| Field | |
|-------|-|
| `timestamp` | When Plik sends the message |
| `text`, `message` | The same sentence: Slack and Telegram read `text`, Gotify and Apprise read `message` |
| `file.url` | Left out for a one-shot file, unless Plik [waits for the answer](#wait-for-an-answer): to open it would delete the file |
| `file.path` | The file on the disk, only with the `file` [data backend](/backends/data). Read it, don't change it, unless Plik [waits for the answer](#wait-for-an-answer). With Docker, the program needs the same volume at the same place |
| `upload.files` | All the files of the upload with their status, so a program knows [when the last one is there](#one-email-per-upload). 600 files make a message of 135 kB, and some programs refuse more than 100 kB by default |
| `upload.uploadIp` | Behind a proxy, set `SourceIpHeader` |
| `owner` | Left out for an upload without account |

The API token and the password of the upload are never in the message. The upload token is only there when Plik [waits for the answer](#wait-for-an-answer).

With `WebhookMetadata = false`, the message has no `file`, `upload` nor `owner`, and the sentence doesn't say who sent the file. Use it with a hosted chat, so that email and IP addresses don't go there.

## Delivery

Without [`WebhookBlocking`](#wait-for-an-answer):

- Plik never waits for the webhook: the file can be downloaded at once.
- Each message is sent once, and the webhook has 10 seconds to answer with a `2xx` status. After that, or if Plik stops, the message is lost.
- At most 5 messages are sent at the same time, and 1,000 wait. Plik drops the next ones.
- Lost messages are in the log and in the [metric](/reference/metrics#webhook) `plik_webhook_request_total`, but not all of them when Plik stops.
- Redirects are refused.

To protect your webhook, put a login in the address: `https://plik:secret@hooks.example.com/plik`. Plik never shows this login, nor the rest of the address after the name of the server.

## Wait for an Answer

With `WebhookBlocking`, a file can't be downloaded until the webhook says yes.

```toml
WebhookURL      = "https://hooks.example.com/plik"
WebhookBlocking = true
```

The message is the same, with the status `processing` in `file` and the upload token in `upload`. The webhook answers with a `2xx` status and one of these:

| Answer | What Plik does |
|--------|----------------|
| `{"status": "uploaded"}` | The file can be downloaded |
| `{"status": "removed", "reason": "virus found"}` | Removes the file. Everybody who opens the link sees the reason, up to 200 characters |
| `{"status": "processing"}` | Keeps the file hidden, and asks again 30 seconds later |
| An error, no answer after one hour, or another answer | Keeps the file hidden, and asks again later |

**When the webhook is down**, the files wait in line, also after a restart of Plik. Plik tries again after 1, 2, 4, 8, 16, then every 30 seconds. Once the webhook is back, they go through 5 at a time. A new file is always sent at once. Plik never shows a file without an answer, and stops asking when the file is deleted or the upload expires.

- **The sender doesn't wait.** The page shows "Processing…" and follows the file by itself. `plik` and curl print the link at once, and it works after the yes.
- **Others** see the name of the file and "Processing…". An archive leaves the file out.
- **For a long job, or when a person decides**, answer `processing` until it's done. A long call holds one of the 5 calls that Plik makes at the same time, and a proxy can cut it.
- **To read the file**, use `file.path`, or get `file.url` with the upload token in the header `X-UploadToken`. It doesn't count as a download. Read a one-shot file before you answer: after the yes, it is deleted once read.
- **To change the file**, edit it at `file.path`, keep it readable by Plik, then answer `uploaded`: a watermark, a smaller photo. Plik updates its size and its checksum.
- The same file can be sent twice, for example if Plik stops during a call. If you change files, remember what you did.
- [Streaming](./streaming) is disabled, because Plik never stores these files. With [end-to-end encryption](./encryption), the webhook can't read the files: `upload.e2ee` tells it.
- If you turn `WebhookBlocking` off, the files that still wait stay hidden.

## Examples

### ntfy, Gotify and Apprise

They need no script:

::: v-pre
| Service | `WebhookURL` |
|---------|--------------|
| [ntfy](https://ntfy.sh) | `https://ntfy.example.com/plik?tpl=yes&m={{.message}}` |
| [Gotify](https://gotify.net) | `https://gotify.example.com/message?token=...` |
| [Apprise](https://github.com/caronc/apprise-api) | `https://apprise.example.com/notify/plik?:message=body` |
:::

ntfy refuses a message over 128 KB, about 500 files in one upload. `WebhookMetadata = false` avoids it.

### Antivirus

This script removes the files that [ClamAV](https://www.clamav.net) refuses. Run it with `python3 antivirus.py` as the user of Plik, so that it can read the files, and set `WebhookURL = "http://127.0.0.1:9000"`, `WebhookBlocking = true` and `FeatureE2EE = "disabled"`: an antivirus finds nothing in an encrypted file. It needs `clamdscan`, and the `file` [data backend](/backends/data).

```python
# Removes the files that ClamAV refuses
import json, subprocess
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ANSWERS = {0: {"status": "uploaded"}, 1: {"status": "removed", "reason": "refused by the antivirus"}}

class Webhook(BaseHTTPRequestHandler):
    def do_POST(self):
        call = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        scan = subprocess.run(["clamdscan", "--fdpass", call["file"]["path"]])
        answer = ANSWERS.get(scan.returncode)
        self.send_response(200 if answer else 500)  # 500: Plik asks again later
        self.end_headers()
        self.wfile.write(json.dumps(answer).encode())

ThreadingHTTPServer(("127.0.0.1", 9000), Webhook).serve_forever()
```

Add these lines to `clamd.conf`. Without them, ClamAV says that a big file is clean without reading all of it, from 25 MB with some packages. With them, it refuses the files over 2 GB.

```
MaxFileSize 2000M
MaxScanSize 2000M
AlertExceedsMax yes
```

### One email per upload

This script sends one email to the owner, once all the files of the upload have arrived. Run it with `python3 notify.py`, and set `WebhookURL = "http://127.0.0.1:9000"`. With Docker, `127.0.0.1` is the container itself: use the address of the computer that runs the script, such as `172.17.0.1`, here and in the last line of the script.

No email leaves if one of the files never arrives. This script gives no answer: don't use it with `WebhookBlocking`.

```python
# Emails the owner once all the files have arrived
import json, smtplib
from email.message import EmailMessage
from http.server import BaseHTTPRequestHandler, HTTPServer

done = set()  # The last two files can arrive together, and each would send an email

class Webhook(BaseHTTPRequestHandler):
    def do_POST(self):
        call = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        files = [f for f in call["upload"]["files"] if f["status"] not in ("removed", "deleted")]
        email = call.get("owner", {}).get("email")
        key = (call["upload"]["id"], len(files))
        if email and key not in done and all(f["status"] == "uploaded" for f in files):
            mail = EmailMessage()
            mail["From"], mail["To"] = "plik@example.com", email
            mail["Subject"] = f"{len(files)} file(s) arrived"
            mail.set_content(call["url"])
            with smtplib.SMTP("localhost") as smtp:
                smtp.send_message(mail)
            done.add(key)
        self.send_response(200)
        self.end_headers()

HTTPServer(("127.0.0.1", 9000), Webhook).serve_forever()
```

## Several Servers

With several Plik servers on one database, set the same `WebhookURL` on each of them. They must all send to the same program, or none of them sees every file.

Before you turn `WebhookBlocking` on, stop all the servers: an old one still lets the files through.
