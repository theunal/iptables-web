# iptables Command Reference

A collection of common `iptables` and `ip6tables` commands, options, and practical scenarios for Linux administrators and learners.

## 1. Basic concepts

- **Table**: groups rules by purpose. The common tables are `raw` (before connection tracking), `mangle` (packet modification), `nat` (address translation), and `filter` (packet filtering).
- **Chain**: a processing path inside a table, such as `INPUT`, `OUTPUT`, `FORWARD`, `PREROUTING`, and `POSTROUTING`. Users can also create custom chains.
- **Rule**: a match specification plus a target action. Rules are evaluated from top to bottom.
- **Target**: the action taken on a match, for example `ACCEPT`, `DROP`, `REJECT`, `LOG`, `SNAT`, or `DNAT`.

IPv6 uses the `ip6tables` command. The syntax is essentially the same as IPv4; only address formats and available modules differ.

## 2. Command structure

```bash
iptables [-t table] COMMAND [chain] [matches] [-j target]
```

Common global options:

| Option | Description |
| --- | --- |
| `-t` | Select the table; defaults to `filter`. |
| `-L` | List rules in a chain. Combine with `-n` (numeric output), `-v` (counters), and `--line-numbers`. |
| `-A` / `-I` / `-D` / `-R` | Append, insert, delete, or replace a rule. |
| `-F` / `-Z` / `-X` | Flush rules, zero counters, or delete a custom chain. |
| `-P` | Set the default policy of a built-in chain. |
| `-j` | Jump to a target action. |
| `-m` | Load a match module such as `state`, `conntrack`, or `limit`. |

## 3. Common commands

### 3.1 View existing rules

```bash
iptables -L -n -v --line-numbers
iptables -t nat -L -n -v
ip6tables -t filter -L INPUT -n
```

### 3.2 Set default policies

```bash
iptables -P INPUT DROP
iptables -P FORWARD DROP
iptables -P OUTPUT ACCEPT
```

### 3.3 Allow SSH, HTTP, and HTTPS

```bash
iptables -A INPUT -p tcp --dport 22 -s 10.0.0.0/24 -m state --state NEW,ESTABLISHED -j ACCEPT
iptables -A OUTPUT -p tcp --sport 22 -m state --state ESTABLISHED -j ACCEPT
iptables -A INPUT -p tcp --dport 80 -m state --state NEW -j ACCEPT
iptables -A INPUT -p tcp --dport 443 -m state --state NEW -j ACCEPT
```

### 3.4 Reject traffic or rate-limit connections

```bash
iptables -A INPUT -p tcp --dport 25 -j REJECT --reject-with icmp-port-unreachable
iptables -A INPUT -p tcp --dport 22 -m state --state NEW -m recent --set --name SSH
iptables -A INPUT -p tcp --dport 22 -m state --state NEW -m recent --update --seconds 60 --hitcount 5 --name SSH -j DROP
```

### 3.5 NAT and port forwarding

```bash
# SNAT for internal hosts accessing the Internet
iptables -t nat -A POSTROUTING -s 192.168.0.0/24 -o eth0 -j SNAT --to-source 203.0.113.10
# Use MASQUERADE when the external address is dynamic (for example PPPoE)
iptables -t nat -A POSTROUTING -s 10.10.0.0/16 -o ppp0 -j MASQUERADE

# DNAT: forward external traffic to an internal host
iptables -t nat -A PREROUTING -d 203.0.113.10/32 -p tcp --dport 2222 -j DNAT --to-destination 192.168.0.10:22
iptables -A FORWARD -p tcp -d 192.168.0.10 --dport 22 -m state --state NEW,ESTABLISHED,RELATED -j ACCEPT
iptables -A FORWARD -p tcp -s 192.168.0.10 --sport 22 -m state --state ESTABLISHED -j ACCEPT
```

### 3.6 Transparent proxy and port redirection

```bash
# Redirect port 80 traffic to local port 8080 (for example an HTTP proxy)
iptables -t nat -A PREROUTING -i eth0 -p tcp --dport 80 -j REDIRECT --to-ports 8080
```

### 3.7 Logging and rate limiting

```bash
iptables -A INPUT -p tcp --dport 22 -m limit --limit 3/min -j LOG --log-prefix "SSH attempt: "
iptables -A INPUT -p icmp -m limit --limit 1/s --limit-burst 5 -j ACCEPT
iptables -A INPUT -p icmp -j DROP
```

### 3.8 Save and restore

```bash
iptables-save > /etc/iptables/rules.v4
ip6tables-save > /etc/iptables/rules.v6
iptables-restore < /etc/iptables/rules.v4
ip6tables-restore < /etc/iptables/rules.v6
```

## 4. Scenario examples

### Scenario A: allow SSH only from a specific subnet

```bash
iptables -P INPUT DROP
iptables -P FORWARD DROP
iptables -P OUTPUT ACCEPT
iptables -A INPUT -i lo -j ACCEPT
iptables -A INPUT -m state --state ESTABLISHED,RELATED -j ACCEPT
iptables -A INPUT -p tcp --dport 22 -s 192.168.1.0/24 -m state --state NEW -j ACCEPT
iptables -A INPUT -j LOG --log-prefix "DROP INPUT: "
```

### Scenario B: SNAT and firewall for a dual-NIC gateway

```bash
# Enable kernel forwarding
sysctl -w net.ipv4.ip_forward=1

# NAT for outbound traffic
iptables -t nat -A POSTROUTING -o eth0 -j MASQUERADE

# Forwarding policy
iptables -A FORWARD -i eth1 -o eth0 -m state --state NEW,ESTABLISHED,RELATED -j ACCEPT
iptables -A FORWARD -i eth0 -o eth1 -m state --state ESTABLISHED,RELATED -j ACCEPT

# Block unsolicited inbound traffic from the Internet
iptables -A FORWARD -i eth0 -o eth1 -j DROP
```

### Scenario C: IPv6 inbound access limited to ports 80 and 443

```bash
ip6tables -P INPUT DROP
ip6tables -P FORWARD DROP
ip6tables -P OUTPUT ACCEPT
ip6tables -A INPUT -i lo -j ACCEPT
ip6tables -A INPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
ip6tables -A INPUT -p tcp --dport 80 -j ACCEPT
ip6tables -A INPUT -p tcp --dport 443 -j ACCEPT
```

### Scenario D: limit concurrent connections from a single IP

```bash
iptables -A INPUT -p tcp --syn --dport 80 -m connlimit --connlimit-above 50 --connlimit-mask 32 -j REJECT
```

## 5. Troubleshooting tips

1. **Rules conflict with nftables**: on modern kernels, check which backend is active with `iptables -V`; install `iptables-legacy` if you need the legacy backend.
2. **Module unavailable**: errors such as `-m conntrack` failing usually mean the `nf_conntrack` module is not loaded or the matching package is missing.
3. **Rule order**: iptables evaluates rules in order. Use `--line-numbers` to inspect positions and `-I`/`-R` to adjust them.
4. **Debugging**: use the `LOG` target and inspect `dmesg` or `/var/log/messages` to see which packets are being processed or dropped.
5. **Persistence**: rules must be reloaded after a reboot. Use `iptables-save` with `systemd`, `/etc/rc.local`, or your distribution's `netfilter-persistent` tooling. With iptables-web, configure `IPT_WEB_SAVE_V4`/`IPT_WEB_SAVE_V6`, save a snapshot from the sidebar, and optionally enable `IPT_WEB_RESTORE_ON_START=true`.

## 6. Further reading

- `man iptables` and `man ip6tables`
- `man iptables-extensions`
- Official Netfilter documentation at netfilter.org

With iptables-web you can run these commands from the Web UI, observe their effect, and export or import rule sets to reduce the learning curve.
