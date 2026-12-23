Name:           sld-agent
Version:        1.1.0
Release:        1
Summary:        SLD-Network Print Agent (Simple Label Designer - Network Edition)
License:        GPL-3.0-or-later
Vendor:         CORESYSTEM VN
Packager:       CORESYSTEM VN <support@coresystem.vn>
URL:            https://github.com/withcoresystem/SLD-Network
Source0:        sld-agent
Source1:        sld-agent.service
Source2:        agent-config.example.json
BuildArch:      x86_64
Requires:       systemd
Requires(pre):  shadow-utils

%description
SLD-Network Print Agent is part of Simple Label Designer - Network Edition.
It claims print jobs from SLD-Network over outbound HTTPS and prints them
through Windows spooler, CUPS, USB or raw TCP.

The package installs the binary, systemd unit and an example config. Place the
per-agent config downloaded from SLD-Network at /etc/sld-agent/config.json,
then enable the service.

%prep

%build

%install
install -d %{buildroot}/usr/local/bin
install -m 0755 %{SOURCE0} %{buildroot}/usr/local/bin/sld-agent
install -d %{buildroot}/usr/lib/systemd/system
install -m 0644 %{SOURCE1} %{buildroot}/usr/lib/systemd/system/sld-agent.service
install -d %{buildroot}/etc/sld-agent
install -m 0644 %{SOURCE2} %{buildroot}/etc/sld-agent/config.json.example
install -d %{buildroot}/var/lib/sld-agent

%pre
getent group sld-agent >/dev/null || groupadd -r sld-agent
getent passwd sld-agent >/dev/null || useradd -r -g sld-agent -d /var/lib/sld-agent -s /sbin/nologin -c "SLD Network Print Agent" sld-agent

%post
install -d -o sld-agent -g sld-agent -m 0700 /var/lib/sld-agent
install -d -o root -g sld-agent -m 0750 /etc/sld-agent
%systemd_post sld-agent.service
if [ -f /etc/sld-agent/config.json ]; then
  chown sld-agent:sld-agent /etc/sld-agent/config.json
  chmod 600 /etc/sld-agent/config.json
  systemctl enable sld-agent.service >/dev/null 2>&1 || true
  systemctl restart sld-agent.service >/dev/null 2>&1 || true
else
  echo "SLD agent config missing: place agent-config.json at /etc/sld-agent/config.json"
  echo "Then run: systemctl enable --now sld-agent"
fi
restorecon -F /usr/local/bin/sld-agent >/dev/null 2>&1 || true

%preun
%systemd_preun sld-agent.service

%postun
%systemd_postun_with_restart sld-agent.service

%files
%attr(0755,root,root) /usr/local/bin/sld-agent
%attr(0644,root,root) /usr/lib/systemd/system/sld-agent.service
%attr(0644,root,root) /etc/sld-agent/config.json.example
%dir %attr(0750,root,sld-agent) /etc/sld-agent
%dir %attr(0700,sld-agent,sld-agent) /var/lib/sld-agent

%changelog
* Wed Dec 23 2026 CORESYSTEM VN <support@coresystem.vn> - 1.1.0-1
- Release 1.1.0: web designer, schema v3 templates, static file connectors, SBPL/DPL/IPL raster protocols

* Fri Dec 11 2026 CORESYSTEM VN <support@coresystem.vn> - 1.0.0-1
- Initial SLD Network Print Agent package
