package store

import (
	"errors"
	"testing"
)

func TestXEC2ImagesCatalog(t *testing.T) {
	t.Parallel()
	imgs := ListXEC2Images()
	if len(imgs) < 12 {
		t.Fatalf("want ≥12 images, got %d", len(imgs))
	}
	if _, err := GetXEC2Image(XEC2ImageKaliRolling); err != nil {
		t.Fatal(err)
	}
	if _, err := GetXEC2Image(XEC2ImageKaliXFCE); err != nil {
		t.Fatal(err)
	}
	if _, err := GetXEC2Image(XEC2ImageUbuntu2404Desktop); err != nil {
		t.Fatal(err)
	}
	if _, err := GetXEC2Image(XEC2ImagePopOSDesktop); err != nil {
		t.Fatal(err)
	}
	if _, err := GetXEC2Image(XEC2ImageParrotDesktop); err != nil {
		t.Fatal(err)
	}
	xvdi, err := GetXEC2Image(XEC2ImageXVDIUbuntu2404)
	if err != nil {
		t.Fatal(err)
	}
	if xvdi.OSType != XEC2OSLinux || xvdi.MinRAMMB != 4096 || xvdi.MinDiskGB != 50 {
		t.Fatalf("xvdi workstation: %+v", xvdi)
	}
	if _, err := GetXEC2Image(XEC2ImageRouterOS); err != nil {
		t.Fatal(err)
	}
	u24, err := GetXEC2Image(XEC2ImageUbuntu2404)
	if err != nil {
		t.Fatal(err)
	}
	if u24.OSType != XEC2OSLinux || u24.MinRAMMB != 1024 || u24.MinDiskGB != 20 {
		t.Fatalf("ubuntu2404: %+v", u24)
	}
	desk, err := GetXEC2Image(XEC2ImageUbuntu2404Desktop)
	if err != nil {
		t.Fatal(err)
	}
	if desk.MinRAMMB != 4096 || desk.MinDiskGB != 40 {
		t.Fatalf("ubuntu desktop: %+v", desk)
	}
	win, err := GetXEC2Image(XEC2ImageWin2022)
	if err != nil {
		t.Fatal(err)
	}
	if win.OSType != XEC2OSWindows || win.MinRAMMB != 4096 || win.MinDiskGB != 60 {
		t.Fatalf("win2022: %+v", win)
	}
	if _, err := GetXEC2Image("ami-missing"); !errors.Is(err, ErrXEC2UnknownImage) {
		t.Fatalf("want unknown image, got %v", err)
	}
}

func TestXEC2ValidateImageForPlan(t *testing.T) {
	t.Parallel()
	nano, _ := GetXEC2Plan("ec2.nano")
	micro, _ := GetXEC2Plan("ec2.micro")
	small, _ := GetXEC2Plan("ec2.small")

	if _, err := ValidateXEC2ImageForPlan(XEC2ImageUbuntu2404, *nano); err != nil {
		t.Fatalf("ubuntu on nano: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageWin2022, *nano); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("windows on nano: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageWin2022, *micro); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("windows on micro: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageWin2022, *small); err != nil {
		t.Fatalf("windows on small: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageKaliRolling, *nano); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("kali on nano: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageKaliRolling, *micro); err != nil {
		t.Fatalf("kali on micro: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageKaliXFCE, *micro); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("kali xfce on micro: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageKaliXFCE, *small); err != nil {
		t.Fatalf("kali xfce on small: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageUbuntu2404Desktop, *small); err != nil {
		t.Fatalf("ubuntu desktop on small: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImagePopOSDesktop, *nano); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("pop on nano: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageParrotDesktop, *small); err != nil {
		t.Fatalf("parrot on small: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageXVDIUbuntu2404, *micro); !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("xvdi on micro: want plan too small, got %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageXVDIUbuntu2404, *small); err != nil {
		t.Fatalf("xvdi on small: %v", err)
	}
	if _, err := ValidateXEC2ImageForPlan(XEC2ImageRouterOS, *nano); err != nil {
		t.Fatalf("routeros on nano: %v", err)
	}
}

func TestXEC2CreateWithImageID(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	// Windows image on nano → reject.
	err := st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID,
		Name:     "win-bad",
		PlanName: "ec2.nano",
		ImageID:  XEC2ImageWin2022,
	})
	if !errors.Is(err, ErrXEC2ImagePlanTooSmall) {
		t.Fatalf("want plan too small, got %v", err)
	}

	// Unknown image.
	err = st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID,
		Name:     "bad-ami",
		PlanName: "ec2.small",
		ImageID:  "ami-nope",
	})
	if !errors.Is(err, ErrXEC2UnknownImage) {
		t.Fatalf("want unknown image, got %v", err)
	}

	// Ubuntu image sets/matches linux OS.
	inst := &XEC2Instance{
		ClientID: client.ID,
		Name:     "ubu-24",
		PlanName: "ec2.micro",
		ImageID:  XEC2ImageUbuntu2404,
	}
	if err := st.CreateXEC2Instance(inst); err != nil {
		t.Fatalf("ubuntu create: %v", err)
	}
	if inst.OSType != XEC2OSLinux || inst.ImageID != XEC2ImageUbuntu2404 {
		t.Fatalf("after create: %+v", inst)
	}

	// OS mismatch with image.
	err = st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID,
		Name:     "mismatch",
		PlanName: "ec2.small",
		ImageID:  XEC2ImageUbuntu2204,
		OSType:   XEC2OSWindows,
	})
	if !errors.Is(err, ErrXEC2InvalidOS) {
		t.Fatalf("os mismatch: %v", err)
	}

	// Windows on small OK.
	win := &XEC2Instance{
		ClientID: client.ID,
		Name:     "win-ok",
		PlanName: "ec2.small",
		ImageID:  XEC2ImageWin2022,
	}
	if err := st.CreateXEC2Instance(win); err != nil {
		t.Fatalf("windows create: %v", err)
	}
	if win.OSType != XEC2OSWindows {
		t.Fatalf("windows os: %s", win.OSType)
	}
}
