use crate::tls::trusting;
use crate::types::{GetOperationOptions, Operation};
use reqwest::blocking::{Client as Http, Response};
use reqwest::{redirect, Method};
use serde::{de::DeserializeOwned, Deserialize, Serialize};
use std::collections::BTreeMap;
use std::fmt::{self, Display};
use std::io::{BufRead, BufReader, Read};
use std::marker::PhantomData;
use std::time::Duration;

/// Why a call did not give its result.
#[derive(Debug)]
#[non_exhaustive]
pub enum Error {
    /// The server refused the request.
    Api(ApiError),
    /// The operation that [`Client::wait`] waited for ended on a failure.
    Operation(Box<Operation>),
    /// The server did not answer, or its certificate is not known.
    Transport(Box<dyn std::error::Error + Send + Sync>),
    /// The answer or the request is not what this version expects.
    Json(serde_json::Error),
    /// What the caller gave cannot be used.
    Invalid(String),
}

/// The refusal of the server. `code` is stable and made for programs.
#[derive(Clone, Debug, Default, Deserialize)]
#[serde(default)]
pub struct ApiError {
    /// The status of the HTTP answer.
    #[serde(skip)]
    pub status: u16,
    /// Such as `not_found`. Empty when the answer does not come from VirtualFleet.
    pub code: String,
    pub message: String,
    pub details: BTreeMap<String, String>,
}

impl Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Error::Transport(e) => {
                write!(f, "{e}")?;
                let mut cause = e.source(); // where the real reason is
                while let Some(e) = cause {
                    write!(f, ": {e}")?;
                    cause = e.source();
                }
                Ok(())
            }
            Error::Api(e) if e.message.is_empty() => write!(f, "the server answered {}", e.status),
            Error::Api(e) => f.write_str(&e.message),
            Error::Operation(o) => match &o.error {
                Some(message) => f.write_str(message),
                None => write!(f, "the operation {} failed", o.id),
            },
            Error::Json(e) => write!(f, "{e}"),
            Error::Invalid(message) => f.write_str(message),
        }
    }
}

impl std::error::Error for Error {}

impl From<reqwest::Error> for Error {
    fn from(e: reqwest::Error) -> Self {
        Error::Transport(Box::new(e))
    }
}

impl From<std::io::Error> for Error {
    fn from(e: std::io::Error) -> Self {
        Error::Transport(Box::new(e))
    }
}

impl From<serde_json::Error> for Error {
    fn from(e: serde_json::Error) -> Self {
        Error::Json(e)
    }
}

/// One method for each operation of the API of VirtualFleet.
///
/// A client can be shared by several threads. Its calls block: in asynchronous code, make them
/// in a thread of their own, such as those of `spawn_blocking`.
#[derive(Clone)]
pub struct Client {
    http: Http,
    base: String,
    token: String,
}

/// The settings of a [`Client`].
pub struct Builder {
    url: String,
    token: String,
    ca: Option<Vec<u8>>,
    timeout: Duration,
}

impl Builder {
    /// The certificate of the server, in PEM, when the system does not know it.
    pub fn ca(mut self, pem: impl Into<Vec<u8>>) -> Self {
        self.ca = Some(pem.into());
        self
    }

    /// How long to wait for the next byte: 90 seconds by default.
    pub fn timeout(mut self, timeout: Duration) -> Self {
        self.timeout = timeout;
        self
    }

    pub fn build(self) -> Result<Client, Error> {
        let mut http = Http::builder()
            .redirect(redirect::Policy::none())
            .no_proxy()
            .timeout(self.timeout)
            .user_agent("virtualfleet-sdk-rust");
        if let Some(pem) = &self.ca {
            http = http.tls_backend_preconfigured(trusting(pem).map_err(Error::Invalid)?);
        }
        Ok(Client {
            http: http.build()?,
            base: format!("{}/api/v1", self.url.trim_end_matches('/')),
            token: self.token,
        })
    }
}

impl Client {
    /// Talks to a server whose certificate the system knows. `url` is such as
    /// `https://fleet.example.org:7443`, and `token` an API token.
    pub fn new(url: &str, token: &str) -> Client {
        Client::builder(url, token)
            .build()
            .expect("the system has no certificate")
    }

    pub fn builder(url: &str, token: &str) -> Builder {
        Builder {
            url: url.into(),
            token: token.into(),
            ca: None,
            timeout: Duration::from_secs(90),
        }
    }

    /// Waits until an operation ends, and gives its final state.
    pub fn wait(&self, operation: &Operation) -> Result<Operation, Error> {
        let mut current = operation.clone();
        loop {
            match current.status.as_str() {
                "succeeded" => return Ok(current),
                "failed" => return Err(Error::Operation(Box::new(current))),
                _ => {}
            }
            current = self.get_operation(&current.id, &GetOperationOptions { wait: Some(30) })?;
        }
    }

    pub(crate) fn json<T: DeserializeOwned>(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<T, Error> {
        Ok(serde_json::from_slice(
            &self.bytes(verb, path, query, body)?,
        )?)
    }

    pub(crate) fn maybe<T: DeserializeOwned>(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<Option<T>, Error> {
        let data = self.bytes(verb, path, query, body)?;
        if data.is_empty() {
            return Ok(None);
        }
        Ok(Some(serde_json::from_slice(&data)?))
    }

    pub(crate) fn nothing(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<(), Error> {
        self.bytes(verb, path, query, body).map(|_| ())
    }

    pub(crate) fn text(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<String, Error> {
        Ok(String::from_utf8_lossy(&self.bytes(verb, path, query, body)?).into_owned())
    }

    pub(crate) fn bytes(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<Vec<u8>, Error> {
        read(self.send(verb, path, query, body, "application/json")?)
    }

    pub(crate) fn stream<T: DeserializeOwned>(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
    ) -> Result<Events<T>, Error> {
        let response = self.send(verb, path, query, body, "text/event-stream")?;
        Ok(Events {
            lines: Some(BufReader::new(response)),
            item: PhantomData,
        })
    }

    fn send(
        &self,
        verb: &str,
        path: &str,
        query: Query,
        body: Option<&impl Serialize>,
        accept: &str,
    ) -> Result<Response, Error> {
        if path.contains("//") || path.ends_with('/') {
            return Err(Error::Invalid("a name is missing".into()));
        }
        let method = Method::from_bytes(verb.as_bytes()).expect("the methods are written here");
        let mut request = self
            .http
            .request(method, format!("{}{path}{}", self.base, query.0))
            .header("Accept", accept);
        if !self.token.is_empty() {
            request = request.bearer_auth(&self.token);
        }
        if let Some(body) = body {
            request = request
                .header("Content-Type", "application/json")
                .body(serde_json::to_vec(body)?);
        }
        let response = request.send()?;
        if response.status().is_success() {
            return Ok(response);
        }
        let status = response.status().as_u16();
        // Without JSON, it is not from VirtualFleet: a relay in front of it, for example.
        let mut problem: ApiError = serde_json::from_slice(&read(response)?).unwrap_or_default();
        problem.status = status;
        Err(Error::Api(problem))
    }
}

fn read(mut response: Response) -> Result<Vec<u8>, Error> {
    let mut out = Vec::new();
    response.read_to_end(&mut out)?;
    Ok(out)
}

/// What comes from the server as it happens. Dropping it closes the connection.
pub struct Events<T> {
    lines: Option<BufReader<Response>>,
    item: PhantomData<fn() -> T>,
}

impl<T: DeserializeOwned> Events<T> {
    /// Gives the next item, or nothing at the end.
    fn read(&mut self) -> Result<Option<T>, Error> {
        let Some(lines) = &mut self.lines else {
            return Ok(None);
        };
        let (mut kind, mut data) = (String::new(), Vec::<String>::new());
        let mut line = String::new();
        loop {
            line.clear();
            if lines.read_line(&mut line)? == 0 {
                return Ok(None);
            }
            let text = line.trim_end_matches(['\r', '\n']);
            if text.is_empty() {
                if kind == "end" {
                    return Ok(None);
                }
                if !data.is_empty() {
                    return Ok(Some(serde_json::from_str(&data.join("\n"))?));
                }
                kind.clear();
            } else if let Some(value) = text.strip_prefix("event:") {
                kind = value.trim().into();
            } else if let Some(value) = text.strip_prefix("data:") {
                data.push(value.trim_start().into());
            }
        }
    }
}

impl<T: DeserializeOwned> Iterator for Events<T> {
    type Item = Result<T, Error>;

    fn next(&mut self) -> Option<Self::Item> {
        let item = self.read().transpose();
        if !matches!(item, Some(Ok(_))) {
            self.lines = None; // nothing comes after the end, nor after an error
        }
        item
    }
}

/// The query of an address.
pub(crate) struct Query(String);

impl Query {
    pub fn new() -> Query {
        Query(String::new())
    }

    pub fn add(&mut self, name: &str, value: Option<&impl Display>) {
        if let Some(value) = value {
            self.0.push(if self.0.is_empty() { '?' } else { '&' });
            self.0.push_str(name);
            self.0.push('=');
            self.0.push_str(&segment(&value.to_string()));
        }
    }
}

/// Escapes a name for an address.
pub(crate) fn segment(value: &str) -> String {
    let mut out = String::new();
    for byte in value.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'.' | b'_' | b'~' => {
                out.push(byte as char)
            }
            _ => out.push_str(&format!("%{byte:02X}")),
        }
    }
    out
}
