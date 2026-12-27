%global debug_package %{nil}

Name:           maiimg
Version:        %{maiimg_version}
Release:        1
Summary:        Offline cropper for images and animated GIFs
License:        LicenseRef-Proprietary
URL:            https://www.modelai.website/
ExclusiveArch:  x86_64 aarch64
Requires:       gtk4
Requires:       webkitgtk6.0
Requires:       libX11
Requires:       xdg-utils

%description
Crop images and animated GIFs and cover details using exact pixel controls.

%install
install -Dm0755 "%{_sourcedir}/maiimg" "%{buildroot}%{_bindir}/maiimg"
install -Dm0644 "%{_sourcedir}/website.modelai.MAImg.desktop" "%{buildroot}%{_datadir}/applications/website.modelai.MAImg.desktop"
install -Dm0644 "%{_sourcedir}/website.modelai.MAImg.png" "%{buildroot}%{_datadir}/icons/hicolor/512x512/apps/website.modelai.MAImg.png"
install -Dm0644 "%{_sourcedir}/LICENSE" "%{buildroot}%{_licensedir}/maiimg/LICENSE"
install -Dm0644 "%{_sourcedir}/THIRD_PARTY_NOTICES.txt" "%{buildroot}%{_licensedir}/maiimg/THIRD_PARTY_NOTICES.txt"

%files
%{_bindir}/maiimg
%{_datadir}/applications/website.modelai.MAImg.desktop
%{_datadir}/icons/hicolor/512x512/apps/website.modelai.MAImg.png
%license %{_licensedir}/maiimg
