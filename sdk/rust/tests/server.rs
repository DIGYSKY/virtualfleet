// Run by test/sdk, which starts the servers: make sdk-check
use std::time::Duration;
use virtualfleet::{types::*, Client, Error};

fn env(name: &str) -> String {
    std::env::var(name).expect("run it with make sdk-check")
}

fn real(token: &str) -> Client {
    Client::builder(&env("VF_URL"), token)
        .ca(std::fs::read(env("VF_CA")).unwrap())
        .build()
        .unwrap()
}

fn refused<T>(result: Result<T, Error>, status: u16, code: &str) -> virtualfleet::ApiError {
    match result {
        Err(Error::Api(e)) => {
            assert_eq!((e.status, e.code.as_str()), (status, code));
            e
        }
        Err(e) => panic!("{e}"),
        Ok(_) => panic!("it was accepted"),
    }
}

#[test]
fn a_real_server() {
    let fleet = real(&env("VF_TOKEN"));
    assert_eq!(fleet.get_session().unwrap().role, "admin");
    assert!(!fleet.get_node().unwrap().name.is_empty());
    refused(real("wrong").get_node(), 401, "unauthorized");
    let stranger = Client::new(&env("VF_URL"), "x").get_node().unwrap_err();
    assert!(stranger.to_string().contains("certificate"), "{stranger}");

    let mut events = fleet.stream_events().unwrap();
    let group = fleet
        .create_group(&GroupCreate {
            name: "rust".into(),
            description: Some("Équipe".into()),
            ..Default::default()
        })
        .unwrap();
    assert_eq!(group.description.as_deref(), Some("Équipe"));
    assert!(events.any(|e| e.unwrap().group.as_deref() == Some("rust")));
    let again = GroupCreate {
        name: "rust".into(),
        ..Default::default()
    };
    refused(fleet.create_group(&again), 409, "name_taken");
    let change = GroupChange {
        max_instances: Some(3),
        ..Default::default()
    };
    fleet
        .plan_change_group("rust", &change, &Default::default())
        .unwrap();
    assert!(fleet.get_group("rust").unwrap().max_instances.unwrap_or(0) == 0);
    let secret = SharedSecretCreate {
        name: "key".into(),
        value: "é&=/ ?".into(),
        ..Default::default()
    };
    fleet.create_secret("rust", &secret).unwrap();
    assert_eq!(fleet.read_secret("rust", "key").unwrap().value, "é&=/ ?");
    let script = ScriptChange {
        text: "echo ok\n".into(),
        ..Default::default()
    };
    fleet.set_script("rust", &script).unwrap();
    fleet.plan_delete_script("rust").unwrap();
    assert!(fleet
        .list_scripts()
        .unwrap()
        .items
        .iter()
        .any(|s| s.name == "rust"));
    fleet.delete_script("rust").unwrap();
    assert!(fleet.download_state().unwrap().len() > 1000);
}

/// This language checks the types: an answer that does not match the contract is an error.
#[test]
fn answers_match_the_contract() {
    let fleet = real(&env("VF_TOKEN"));
    fleet.get_access().unwrap();
    fleet.list_audit(&Default::default()).unwrap();
    fleet.list_instances(&Default::default()).unwrap();
    fleet.list_operations(&Default::default()).unwrap();
    fleet.get_load().unwrap();
    fleet.get_node_history(&Default::default()).unwrap();
    fleet.list_alerts().unwrap();
    fleet.list_channels().unwrap();
    fleet.get_settings().unwrap();
    fleet.list_adoptions().unwrap();
    fleet.list_entrypoints().unwrap();
    fleet.list_groups().unwrap();
    fleet.list_secrets(&Default::default()).unwrap();
    fleet.list_projects().unwrap();
    fleet.list_registries().unwrap();
    fleet.list_forges().unwrap();
    fleet.list_domains().unwrap();
    fleet.list_subdomains().unwrap();
    fleet.list_dns_accesses().unwrap();
    fleet.list_backups(&Default::default()).unwrap();
    fleet.list_backup_destinations().unwrap();
    fleet.list_backup_schedules().unwrap();
    fleet.list_catalog().unwrap();
    fleet.get_updates().unwrap();
    let routine = RoutineChange {
        text: "echo ok\n".into(),
        paused: Some(true),
        ..Default::default()
    };
    fleet.set_routine("rust", &routine).unwrap();
    assert_eq!(
        fleet.get_routine("rust").unwrap().text.as_deref(),
        Some("echo ok\n")
    );
    fleet.list_routines().unwrap();
    fleet.list_executions("rust").unwrap();
    fleet.delete_routine("rust").unwrap();
}

#[test]
fn rare_answers() {
    let fake = Client::new(&env("VF_STUB"), "x");
    let pending = |id: &str| Operation {
        id: id.into(),
        status: "pending".into(),
        ..Default::default()
    };
    assert_eq!(
        fake.wait(&pending("op1")).unwrap().error.as_deref(),
        Some("wait=30")
    );
    let failed = fake.wait(&pending("op2")).unwrap_err();
    assert!(matches!(failed, Error::Operation(_)));
    assert_eq!(failed.to_string(), "no space left");
    let mut change = InstanceChange {
        vcpu: Some(2.0),
        ..Default::default()
    };
    change
        .extra_fields
        .insert("memory".into(), serde_json::Value::Null);
    let changed = fake.change_instance("home/mqtt", &change, &Default::default());
    let changed = changed.unwrap();
    assert_eq!(
        changed.error.as_deref(),
        Some(r#"{"vcpu":2.0,"memory":null}"#)
    );
    assert_eq!(changed.instance, "/api/v1/instances/home%2Fmqtt");
    assert_eq!(changed.extra_fields["future"]["a"], 1);
    assert_eq!(fake.delete_app("done", &Default::default()).unwrap(), None);
    let audit = fake.list_audit(&ListAuditOptions {
        action: vec!["a".into(), "b c".into()],
        limit: Some(5),
        ..Default::default()
    });
    assert_eq!(
        audit.unwrap().extra_fields["query"],
        "action=a&action=b%20c&limit=5"
    );
    let problem = refused(fake.deploy_app("web", None), 400, "invalid_request");
    assert_eq!(
        (problem.message.as_str(), problem.details["field"].as_str()),
        ("body: ", "x")
    );
    refused(fake.get_node(), 502, "");
    refused(fake.get_settings(), 302, "");
    let hurried = Client::builder(&env("VF_STUB"), "x").timeout(Duration::from_millis(300));
    assert!(matches!(
        hurried.build().unwrap().get_load(),
        Err(Error::Transport(_))
    ));
    let unnamed = fake.get_instance("", &Default::default());
    assert!(matches!(unnamed, Err(Error::Invalid(_))));
}

#[test]
fn a_stream_ends_by_itself() {
    let fake = Client::new(&env("VF_STUB"), "x");
    let lines = fake.follow_logs("web", &Default::default()).unwrap();
    let texts: Vec<String> = lines.map(|l| l.unwrap().text).collect();
    assert_eq!(texts, ["démarré ✓", "b"]);
    refused(
        fake.follow_logs("none", &Default::default()),
        404,
        "not_found",
    );
}
