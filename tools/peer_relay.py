"""Configure an already enrolled, owner-authorized Tailscale peer relay.

No cloud provisioning, signup, key handling, billing, firewall or ACL changes.
A successful local setting is not evidence of a working cross-network route.
"""
import argparse
import ipaddress
import json
import re
import subprocess


def port_value(value):
    if not value.isascii() or not value.isdecimal() or not 1024 <= int(value) <= 65535:
        raise argparse.ArgumentTypeError("Use an unprivileged UDP port (1024-65535)")
    return int(value)


def tag_value(value):
    if not re.fullmatch(r"tag:[a-zA-Z][a-zA-Z0-9-]{0,62}", value):
        raise argparse.ArgumentTypeError("Use a dedicated tailnet tag, e.g. tag:pigdesk-relay-cn")
    return value


def endpoint_value(value):
    # Accept one explicitly owned public mapping, never a hostname or URL.
    if value.startswith("["):
        match = re.fullmatch(r"\[([0-9a-fA-F:]+)\]:(\d+)", value)
    else:
        match = re.fullmatch(r"([0-9.]+):(\d+)", value)
    if not match:
        raise argparse.ArgumentTypeError("Expected public IP:UDP-port")
    try:
        ip = ipaddress.ip_address(match.group(1))
        port = port_value(match.group(2))
    except ValueError as e:
        raise argparse.ArgumentTypeError("Invalid endpoint") from e
    if not ip.is_global or ip.is_multicast:
        raise argparse.ArgumentTypeError("Expected global unicast IP")
    return f"[{ip}]:{port}" if ip.version == 6 else f"{ip}:{port}"


def command(*args):
    # CLI output can contain private node IDs or account names. Retain only in
    # memory and report concise errors without echoing the response.
    result = subprocess.run(["tailscale", *args], text=True,
                            capture_output=True, timeout=20, check=False)
    if result.returncode:
        raise RuntimeError("Tailscale CLI failed. Check service permissions and enrollment.")
    return result.stdout


def policy(src, dst):
    if src == dst:
        raise ValueError("Use separate, narrowly scoped client and relay tags.")
    return {"grants": [{"src": [src], "dst": [dst],
                        "app": {"tailscale.com/cap/relay": []}}]}


def run(args):
    if args.mode == "plan":
        print(json.dumps(policy(args.client_tag, args.relay_tag), indent=2))
        print("Merge the grant with the existing tailnet policy; do not replace that policy.")
        print(f"Allow UDP {args.port} on the authorized relay host and its public mapping.")
        print("Check actual phone-to-PC path in PigDesk; local configuration alone is not a verified relay.")
        return
    state = json.loads(command("status", "--json"))
    if state.get("BackendState") != "Running":
        raise RuntimeError("An already authenticated, running Tailscale service is required.")
    if args.mode == "check":
        print("Tailscale service running; peer-relay path and public carrier still require end-to-end testing.")
        return
    # CLI never broadens ACLs or signs into an account.
    if args.mode == "enable":
        opts = [f"--relay-server-port={args.port}"]
        if args.endpoint:
            opts.append(f"--relay-server-static-endpoints={','.join(args.endpoint)}")
        command("set", *opts)
        print("Local relay setting accepted; verify peer-relay traffic from both authorized clients.")
    else:
        command("set", "--relay-server-port=", "--relay-server-static-endpoints=")
        print("Local peer relay disabled.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["plan", "check", "enable", "disable"])
    parser.add_argument("--port", type=port_value, default=40000)
    parser.add_argument("--endpoint", action="append", type=endpoint_value, default=[])
    parser.add_argument("--client-tag", type=tag_value, default="tag:pigdesk-client")
    parser.add_argument("--relay-tag", type=tag_value, default="tag:pigdesk-relay-cn")
    args = parser.parse_args()
    if len(args.endpoint) > 4:
        parser.error("At most four owned endpoints")
    try:
        run(args)
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as e:
        parser.exit(1, f"{e}\n")


if __name__ == "__main__":
    main()
