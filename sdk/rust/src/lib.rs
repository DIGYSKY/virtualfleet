//! Client of the API of VirtualFleet.
//!
//! ```no_run
//! use virtualfleet::{types::StartInstanceOptions, Client};
//!
//! let fleet = Client::new("https://fleet.example.org:7443", "the token");
//! let operation = fleet.start_instance("web", &StartInstanceOptions::default())?;
//! fleet.wait(&operation)?;
//! # Ok::<(), virtualfleet::Error>(())
//! ```

#[rustfmt::skip] // generated
mod client;
mod core;
mod tls;
#[rustfmt::skip] // generated
pub mod types;

pub use crate::core::{ApiError, Builder, Client, Error, Events};
