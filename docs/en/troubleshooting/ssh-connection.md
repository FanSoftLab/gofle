# SSH Connection Troubleshooting

> **Content type**: Troubleshooting — SSH connection problems.
> **Audience**: All users
> **Verified**: 2026-12-28 — matches `pkg/ssh`

## Purpose

Find the cause of an SSH problem and fix it. First try the same login with the standard
client. If it fails too, the problem is in the network or on the server:

```bash
ssh -p 22 user@host "ls -l /var/log/app.log"
```

---

## Connection Refused

The host answers, but nothing listens on this port, or a firewall rejects the connection.

1. Check the port in the connection form. The default is 22.
2. Check it from your computer: `nc -zv host 22`.
3. On the server, check that the SSH service runs: `systemctl status sshd`.

---

## Connection Timeout

The host does not answer in time.

1. Check the host name and the VPN.
2. For a slow network, increase **Settings → Remote → Connection timeout** (at most 120 s).

---

## Too Many Attempts

After 20 failed connections to one host in 5 minutes, GoFLE stops trying for 1 minute, so
that the server does not block you. Wait, then correct the login. The limits are in
**Settings → Remote**.

---

## Authentication Failed

The server rejected the login.

1. Check the username. It is case-sensitive.
2. For a password, check that the server allows it: `PasswordAuthentication yes` in
   `sshd_config`.
3. For a key, check the path to the **private** key and its passphrase.
4. Check that the public key is in `~/.ssh/authorized_keys` on the server.

GoFLE does not read `~/.ssh/config` and does not use the SSH agent. Enter the host, port,
user and key in the form.

---

## Host Key Verification Failed

GoFLE keeps trusted keys in its own `known_hosts` file, in the
[config directory](../configuration/config-files.md#config-directory).

**Unknown host.** This is normal for the first connection. Compare the fingerprint with the
one from the administrator, then click **Trust Host**. To see the fingerprint on the
server:

```bash
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

**"host key mismatch … possible MITM".** The key differs from the saved one. The server was
reinstalled, or someone intercepts the connection. Ask the administrator. If the change is
expected, delete the line of this host from `known_hosts` and connect again.

---

## Remote File Not Found

1. Use **Browse…** to pick the file.
2. Check that the user can read it: `ssh user@host "head -c1 /var/log/app.log"`.

If browsing fails on Alpine or another BusyBox system, install GNU `find` on the server:
`apk add findutils`. You can also enter the path by hand.

---

## Slow Initial Load

GoFLE copies the whole file before it shows it, so the time depends on the file size and
the network. Filters do not make the download shorter.

If the copy stops with "stalled: no data", the server sent nothing for 60 seconds. Increase
**Settings → Remote → Download silence timeout**.

---

## Follow Not Updating

1. Check that follow is on: the status bar shows "Follow: ACTIVE".
2. Check that the file grows on the server.
3. After a dropped connection GoFLE reconnects by itself. It stops if the host key changed
   or the login was rejected: open the log again.
4. After a rotation it can take up to 30 seconds until the new file appears.

---

## Related Information

- [Open Remote Log via SSH](../user-guide/open-remote-ssh.md)
- [Remote Settings](../configuration/settings-ui.md#remote)
- [FTP Connection](ftp-connection.md)
