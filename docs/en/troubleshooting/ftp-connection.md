# FTP/FTPS Connection Troubleshooting

> **Content type**: Troubleshooting — FTP and FTPS connection problems.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches `pkg/ftp`

## Purpose

Find the cause of an FTP problem and fix it. First try the same login with another client.
If it fails too, the problem is in the network or on the server:

```bash
lftp -u user -e "ls /logs; quit" ftp://host
```

---

## Connection Refused

1. Check the port: 21 for plain FTP and explicit FTPS, 990 for implicit FTPS.
2. Check it from your computer: `nc -zv host 21`.
3. If the login works but the file list or the download hangs, the firewall blocks the
   passive mode ports. Open the range set on the server (`pasv_min_port` and
   `pasv_max_port` in vsftpd).

---

## Connecting Never Finishes

GoFLE stops connecting after 30 seconds. If the server accepts the connection but does not
answer, the TLS mode or the port is usually wrong.

---

## Authentication Failed

The server answered "530 Login incorrect".

1. Check the username and the password. Both are case-sensitive.
2. Check that the user is allowed to use FTP, for example in `/etc/vsftpd.userlist`.
3. A password saved for FTPS is not used for plain FTP. Select the FTPS mode or enter the
   password again.

---

## Certificate Trust Failed

GoFLE keeps trusted certificates in `ftp_certs`, in the
[config directory](../configuration/config-files.md#config-directory). It compares the
fingerprint, not the issuer, so a renewed certificate also counts as changed.

**Unknown certificate.** This is normal for the first connection. Compare the fingerprint
with the one from the administrator, then click **Trust Host**. To see it yourself:

```bash
openssl s_client -connect host:21 -starttls ftp </dev/null | openssl x509 -noout -fingerprint -sha256
```

**Changed certificate.** Ask the administrator if the certificate was renewed. If so, delete
the line `host:port` from `ftp_certs` and connect again.

---

## TLS Handshake Failed

The TLS mode does not match the server.

| Mode in the form | CLI flag | Usual port |
|------|----------|------|
| Explicit FTPS | `--tls explicit` (default) | 21 |
| Implicit FTPS | `--tls implicit` | 990 |
| No TLS | `--tls none` | 21 |

If the mode is right, check that the server supports TLS 1.2 or later.

---

## Permission Denied

The server answered "550".

1. Use **Browse…** to pick the file. The paths start at the FTP root of the user, not at the
   root of the server disk.
2. Check that the FTP user can read the file.

---

## Slow Download

GoFLE copies the whole file before it shows it. Filters do not make the download shorter.

If the copy stops with "transfer stalled: no data", the server sent nothing for 60 seconds.
Increase **Settings → Remote → Download silence timeout**.

---

## Follow Not Updating

1. Wait 30 seconds. The size is checked at this interval, which cannot be changed.
2. Check that the file grows on the server.
3. After a dropped connection GoFLE reconnects by itself. It stops if the certificate
   changed or the login was rejected: open the log again.

---

## Related Information

- [Open Remote Log via FTP/FTPS](../user-guide/open-remote-ftp.md)
- [Remote Settings](../configuration/settings-ui.md#remote)
- [SSH Connection](ssh-connection.md)
