// Decoder inputs are never discarded. Limit redundant UI paints only while
// behind, with a periodic paint so continuous motion cannot starve the UI.
fn pigdesk_present(queued: usize, age: std::time::Duration) -> bool {
    queued < 3 || age >= std::time::Duration::from_millis(100)
}

#[cfg(test)]
mod pigdesk_tests {
    use super::pigdesk_present;
    use std::time::Duration;

    #[test]
    fn catch_up_and_flush() {
        assert!(pigdesk_present(0, Duration::ZERO));
        assert!(pigdesk_present(2, Duration::ZERO));
        assert!(!pigdesk_present(3, Duration::from_millis(99)));
        assert!(pigdesk_present(90, Duration::from_millis(100)));
    }
}
