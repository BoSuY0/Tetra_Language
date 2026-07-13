# Hardware Support Matrix

Observed on May 23, 2026 local time on:

- Vendor: `DREAM MACHINES SP. Z O.O.`
- Product: `V3xxSNP_SNN_SNM`
- Board: `V3xxSNP_SNN_SNM`
- BIOS: `INSYDE Corp. 1.07.04TDES`

## Evidence Commands

```sh
for f in sys_vendor product_name board_vendor board_name bios_vendor bios_version; do
  cat "/sys/class/dmi/id/$f"
done

powerprofilesctl get
powerprofilesctl list
nvidia_fields=name,driver_version,power.draw,power.limit
nvidia_fields+=,temperature.gpu,utilization.gpu
nvidia-smi --query-gpu="$nvidia_fields" --format=csv,noheader,nounits
sensors
find /sys/class/hwmon -maxdepth 1 -mindepth 1 -print
find /sys/class/leds -maxdepth 1 -mindepth 1 -printf '%f\n'
cut -d' ' -f1 /proc/modules | rg '^(tuxedo|uniwill|clevo|nvidia|nouveau|i915|amdgpu)'
command -v nbfc || true
command -v nbfc-linux || true
```

## Matrix

- DMI identification
  - Status: Supported.
  - Evidence: DMI reports Dream Machines `V3xxSNP_SNN_SNM`.
  - Notes: used for diagnostics only.
- `powerprofilesctl`
  - Status: Supported.
  - Evidence: `get` returned `performance`; `list` also showed `balanced` and
    `power-saver`.
  - Notes: the safe adapter supports dry-run and allowlisted `set`.
- CPU governor/EPP
  - Status: Supported.
  - Evidence: cpufreq policies report `scaling_governor=performance` and
    `energy_performance_preference=performance`.
  - Notes: writes require `--allow-writes`; dry-run is the default.
- `hwmon` sensors
  - Status: Supported read-only.
  - Evidence: `coretemp`, `BAT0`, `nvme`, `iwlwifi_1`, `acpitz`, `spd5118`,
    and `acpi_fan` devices were found.
  - Notes: used only for temperatures and fan RPM.
- Fan RPM
  - Status: Supported read-only.
  - Evidence: `sensors` showed multiple `acpi_fan` RPM readings.
  - Notes: this is not fan control.
- Fan control
  - Status: Unsupported.
  - Evidence: NBFC-Linux was absent and no control backend was validated.
  - Notes: no EC or fan-register writes are implemented.
- RGB/keyboard backlight
  - Status: Unsupported.
  - Evidence: `/sys/class/leds` exposed no TUXEDO, uniwill, or clevo keyboard
    LED interface.
  - Notes: no RGB support is claimed.
- NVIDIA info
  - Status: Supported read-only.
  - Evidence: `nvidia-smi` reported an RTX 5050 Laptop GPU and driver
    `595.71.05`.
  - Notes: information only; there is no unsafe GPU-control path.
- TUXEDO/DKMS/TCC
  - Status: Unsupported.
  - Evidence: only `tuxedo_compatibility_check` was observed; no useful
    TUXEDO or uniwill platform interface was present.
  - Notes: TUXEDO Control Center is not the control backend.
- NBFC-Linux
  - Status: Unsupported.
  - Evidence: neither `nbfc` nor `nbfc-linux` was found.
  - Notes: the adapter stays status-only until configuration works.

## Current Support Statement

The app supports evidence-backed read-only diagnostics plus allowlisted power
profile and CPU policy operations. It does not support fan control, RGB control,
EC writes, or TUXEDO-specific laptop control on this hardware.
