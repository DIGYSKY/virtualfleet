# Run by test/sdk, which starts the servers: make sdk-check
import os
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent.parent / "src"))

from virtualfleet import ApiError, Client, OperationFailed  # noqa: E402

URL, TOKEN, CA, STUB = (os.environ[n] for n in ("VF_URL", "VF_TOKEN", "VF_CA", "VF_STUB"))


class Server(unittest.TestCase):
    def refused(self, status, code, call, *args, **options):
        with self.assertRaises(ApiError) as caught:
            call(*args, **options)
        self.assertEqual((caught.exception.status, caught.exception.code), (status, code))
        return caught.exception

    def test_a_real_server(self):
        fleet = Client(URL, TOKEN, ca=CA)
        self.assertEqual(fleet.get_session()["role"], "admin")
        self.assertTrue(fleet.get_node()["name"])
        self.refused(401, "unauthorized", Client(URL, "wrong", ca=CA).get_node)
        with self.assertRaisesRegex(OSError, "certificate"):
            Client(URL, TOKEN).get_node()

        events = fleet.stream_events()
        self.assertEqual(fleet.create_group({"name": "py", "description": "Équipe"})["description"], "Équipe")
        next(e for e in events if e["kind"] == "group" and e.get("group") == "py")
        events.close()
        self.refused(409, "name_taken", fleet.create_group, {"name": "py"})
        self.assertIsInstance(fleet.plan_change_group("py", {"max_instances": 3})["actions"], list)
        self.assertFalse(fleet.get_group("py").get("max_instances"))
        fleet.create_secret("py", {"name": "key", "value": "é&=/ ?"})
        self.assertEqual(fleet.read_secret("py", "key")["value"], "é&=/ ?")
        fleet.set_script("py", {"text": "echo ok\n"})
        fleet.plan_delete_script("py")
        self.assertIn("py", [s["name"] for s in fleet.list_scripts()["items"]])
        self.assertIsNone(fleet.delete_script("py"))
        self.assertGreater(len(fleet.download_state()), 1000)

    def test_rare_answers(self):
        fake = Client(STUB, "x")
        self.assertEqual(fake.wait({"id": "op1", "status": "pending"})["error"], "wait=30")
        with self.assertRaisesRegex(OperationFailed, "no space left"):
            fake.wait({"id": "op2", "status": "pending"})
        change = fake.change_instance("home/mqtt", {"memory": None, "vcpu": 2})
        self.assertEqual(change["error"], '{"memory": null, "vcpu": 2}')
        self.assertEqual(change["instance"], "/api/v1/instances/home%2Fmqtt")
        self.assertEqual(change["future"], {"a": 1})
        self.assertIsNone(fake.delete_app("done"))
        self.assertEqual(fake.list_audit(action=["a", "b c"], limit=5)["query"], "action=a&action=b+c&limit=5")
        problem = self.refused(400, "invalid_request", fake.deploy_app, "web")
        self.assertEqual((str(problem), problem.details), ("body: ", {"field": "x"}))
        self.refused(502, "", fake.get_node)
        self.refused(302, "", fake.get_settings)
        with self.assertRaises(TimeoutError):
            Client(STUB, "x", timeout=0.3).get_load()
        with self.assertRaisesRegex(ValueError, "missing"):
            fake.get_instance("")

    def test_a_stream_ends_by_itself(self):
        fake = Client(STUB, "x")
        self.assertEqual([line["text"] for line in fake.follow_logs("web", tail=5)], ["démarré ✓", "b"])
        self.refused(404, "not_found", fake.follow_logs, "none")
