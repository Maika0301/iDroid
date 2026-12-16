# Experimental iOS version compatibility

The current iPhone installation profile is iPhone14,7, iOS 27.2.1 (24B156).
iOS 18, 26 and other 27 builds are not yet supported or boot-tested.

Inspect a locally obtained IPSW without extracting it or touching installed data:

```sh
python3 scripts/inspect-ipsw.py /path/to/firmware.ipsw
python3 tests/host/test_inspect_ipsw.py
```

The inspector checks manifest metadata only. It does not verify Apple signatures,
modify firmware, or change the installer's strict validation.

Next steps: add per-build profiles to Device.java and tools/fwprep/install.go;
validate image layout and shared-cache compatibility; keep roots isolated per
build; run the guest ABI suite and test boot, networking, and authentication
on each version. Do not label versions supported before these tests pass.
