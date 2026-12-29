package fr.virtualfleet.sdk;

import fr.virtualfleet.sdk.Types.*;
import java.nio.file.Path;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Objects;

/** Run by test/sdk, which starts the servers: make sdk-check. */
public final class Check {
    private static final String URL = System.getenv("VF_URL");
    private static final String STUB = System.getenv("VF_STUB");

    public static void main(String[] args) {
        realServer();
        rareAnswers();
        stream();
    }

    private static void equal(Object got, Object want) {
        if (!Objects.equals(got, want)) {
            throw new AssertionError("got " + got + " instead of " + want);
        }
    }

    private static <T extends Throwable> T thrown(Class<T> type, Runnable call) {
        try {
            call.run();
        } catch (Throwable e) {
            if (type.isInstance(e)) {
                return type.cast(e);
            }
            throw new AssertionError("another error", e);
        }
        throw new AssertionError("it was accepted");
    }

    private static ApiException refused(int status, String code, Runnable call) {
        ApiException e = thrown(ApiException.class, call);
        equal(e.status + " " + e.code, status + " " + code);
        return e;
    }

    private static VirtualFleet real(String token) {
        Options options = new Options();
        options.ca = Path.of(System.getenv("VF_CA"));
        return new VirtualFleet(URL, token, options);
    }

    private static void realServer() {
        VirtualFleet fleet = real(System.getenv("VF_TOKEN"));
        equal(fleet.getSession().role, "admin");
        equal(fleet.getNode().name.isEmpty(), false);
        refused(401, "unauthorized", () -> real("wrong").getNode());
        thrown(java.io.UncheckedIOException.class, () -> new VirtualFleet(URL, "x").getNode());

        GroupCreate create = new GroupCreate();
        create.name = "java";
        create.description = "Équipe";
        try (Events<Event> events = fleet.streamEvents()) {
            equal(fleet.createGroup(create).description, "Équipe");
            while (!"java".equals(events.next().group)) {
                // Another language works on the same server.
            }
        }
        refused(409, "name_taken", () -> fleet.createGroup(create));
        GroupChange change = new GroupChange();
        change.maxInstances = 3L;
        equal(fleet.planChangeGroup("java", change).actions != null, true);
        equal(Objects.requireNonNullElse(fleet.getGroup("java").maxInstances, 0L), 0L);
        SharedSecretCreate secret = new SharedSecretCreate();
        secret.name = "key";
        secret.value = "é&=/ ?";
        fleet.createSecret("java", secret);
        equal(fleet.readSecret("java", "key").value, "é&=/ ?");
        ScriptChange script = new ScriptChange();
        script.text = "echo ok\n";
        fleet.setScript("java", script);
        fleet.planDeleteScript("java");
        equal(fleet.listScripts().items.stream().anyMatch(s -> s.name.equals("java")), true);
        fleet.deleteScript("java");
        equal(fleet.downloadState().length > 1000, true);
    }

    private static Operation pending(String id) {
        Operation operation = new Operation();
        operation.id = id;
        operation.status = "pending";
        return operation;
    }

    private static void rareAnswers() {
        VirtualFleet fake = new VirtualFleet(STUB, "x");
        equal(fake.wait(pending("op1")).error, "wait=30");
        equal(thrown(OperationFailedException.class, () -> fake.wait(pending("op2"))).getMessage(), "no space left");
        InstanceChange change = new InstanceChange();
        change.vcpu = 2.0;
        change.extraFields.put("memory", null);
        Operation changed = fake.changeInstance("home/mqtt", change);
        equal(changed.error, "{\"vcpu\":2.0,\"memory\":null}");
        equal(changed.instance, "/api/v1/instances/home%2Fmqtt");
        equal(changed.extraFields.get("future"), Map.of("a", 1));
        equal(fake.deleteApp("done"), null);
        ListAuditOptions options = new ListAuditOptions();
        options.action = List.of("a", "b c");
        options.limit = 5L;
        equal(fake.listAudit(options).extraFields.get("query"), "action=a&action=b+c&limit=5");
        ApiException problem = refused(400, "invalid_request", () -> fake.deployApp("web", null));
        equal(problem.getMessage() + problem.details, "body: {field=x}");
        refused(502, "", fake::getNode);
        refused(302, "", fake::getSettings);
        Options hurried = new Options();
        hurried.timeout = Duration.ofMillis(300);
        thrown(java.io.UncheckedIOException.class, () -> new VirtualFleet(STUB, "x", hurried).getLoad());
        thrown(IllegalArgumentException.class, () -> fake.getInstance(""));
    }

    private static void stream() {
        VirtualFleet fake = new VirtualFleet(STUB, "x");
        List<String> texts = new ArrayList<>();
        try (Events<LogLine> lines = fake.followLogs("web")) {
            for (LogLine line : lines) {
                texts.add(line.text);
            }
        }
        equal(texts, List.of("démarré ✓", "b"));
        refused(404, "not_found", () -> fake.followLogs("none"));
    }
}
