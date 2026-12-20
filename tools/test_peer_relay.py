import argparse
import contextlib
import io
import json
import unittest
from unittest.mock import patch

import peer_relay


class PeerRelayTest(unittest.TestCase):
    def args(self, mode):
        return argparse.Namespace(mode=mode, port=40000, endpoint=[],
                                  client_tag="tag:pigdesk-client",
                                  relay_tag="tag:pigdesk-relay-cn")

    def test_plan_no_cli(self):
        with patch("peer_relay.command") as cli, contextlib.redirect_stdout(io.StringIO()):
            peer_relay.run(self.args("plan"))
            cli.assert_not_called()
        p = peer_relay.policy("tag:pc", "tag:relay")["grants"][0]
        self.assertEqual(p["src"], ["tag:pc"])
        self.assertEqual(p["app"], {"tailscale.com/cap/relay": []})

    def test_running_and_disable(self):
        with patch("peer_relay.command", side_effect=[json.dumps({"BackendState":"Running"}), ""]) as cli:
            with contextlib.redirect_stdout(io.StringIO()):
                peer_relay.run(self.args("enable"))
            self.assertEqual(cli.call_args_list[-1].args, ("set", "--relay-server-port=40000"))
        with patch("peer_relay.command", side_effect=[json.dumps({"BackendState":"Running"}), ""]) as cli:
            with contextlib.redirect_stdout(io.StringIO()):
                peer_relay.run(self.args("disable"))
            self.assertEqual(cli.call_args_list[-1].args, ("set", "--relay-server-port=", "--relay-server-static-endpoints="))

    def test_requires_enrollment_and_rejects_invalid_inputs(self):
        with patch("peer_relay.command", return_value=json.dumps({"BackendState":"NeedsLogin"})) as cli:
            with self.assertRaises(RuntimeError):
                peer_relay.run(self.args("enable"))
            cli.assert_called_once()
        for invalid in ("0", "65536", "-1", "80", "bad"):
            with self.assertRaises(argparse.ArgumentTypeError):
                peer_relay.port_value(invalid)
        for invalid in ("127.0.0.1:40000", "192.168.1.1:40000", "224.1.1.1:40000", "http://host:40000"):
            with self.assertRaises(argparse.ArgumentTypeError):
                peer_relay.endpoint_value(invalid)
        with self.assertRaises(ValueError):
            peer_relay.policy("tag:relay", "tag:relay")


if __name__ == "__main__":
    unittest.main()
