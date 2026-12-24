package test

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gruntwork-io/terratest/modules/files"
	"github.com/gruntwork-io/terratest/modules/logger"
	"github.com/gruntwork-io/terratest/modules/random"
	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/common"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testhelper"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testschematic"
)

const basicExampleTerraformDir = "examples/basic"
const completeExampleTerraformDir = "examples/complete"
const fsCloudExampleTerraformDir = "examples/fscloud"
const gen2bootExampleTerraformDir = "examples/gen2-storage"
const catalogImageExampleTerraformDir = "examples/catalog-image"

// calls vsi module twice on same subnets to check for duplicate names
const multiModuleOneVpcTerraformDir = "examples/multi-profile-one-vpc"

const snapshotExampleTerraformDir = "examples/snapshot"
const fullyConfigFlavorDir = "solutions/fully-configurable"
const quickStartConfigFlavorDir = "solutions/quickstart"

const resourceGroup = "geretain-test-resources"
const region = "au-syd"

// Define a struct with fields that match the structure of the YAML data
const yamlLocation = "../common-dev-assets/common-go-assets/common-permanent-resources.yaml"

var permanentResources map[string]interface{}

// Channel to limit parallel test execution to 6 at a time
var testSemaphore = make(chan struct{}, 6)

// TestMain will be run before any parallel tests, used to read data from yaml for use with tests
func TestMain(m *testing.M) {
	// Read the YAML file contents
	var err error
	permanentResources, err = common.LoadMapFromYaml(yamlLocation)
	if err != nil {
		log.Fatal(err)
	}

	os.Exit(m.Run())
}

// acquireTestSlot acquires a slot to limit parallel execution to 7 tests at a time
func acquireTestSlot() {
	testSemaphore <- struct{}{}
}

// releaseTestSlot releases a slot back to allow other tests to run
func releaseTestSlot() {
	<-testSemaphore
}

func setupOptions(t *testing.T, dir string, prefix string) *testhelper.TestOptions {
	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:       t,
		TerraformDir:  dir,
		Prefix:        prefix,
		ResourceGroup: resourceGroup,
		Region:        region,
		TerraformVars: map[string]interface{}{
			"access_tags":                 permanentResources["accessTags"],
			"existing_sm_instance_guid":   permanentResources["secretsManagerGuid"],
			"existing_sm_instance_region": permanentResources["secretsManagerRegion"],
			"existing_sm_cert_template":   permanentResources["privateCertTemplateName"],
		},
	})
	// need to ignore because of a provider issue: https://github.com/IBM-Cloud/terraform-provider-ibm/issues/5527
	options.IgnoreUpdates = testhelper.Exemptions{
		List: []string{
			fmt.Sprintf("module.slz_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-a-0-%s\"]", options.Prefix, options.Prefix),
			fmt.Sprintf("module.slz_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-b-0-%s\"]", options.Prefix, options.Prefix),
			fmt.Sprintf("module.slz_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-c-0-%s\"]", options.Prefix, options.Prefix),
		},
	}

	return options
}

func TestRunCompleteExample(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	options := setupOptions(t, completeExampleTerraformDir, "slz-vsi-com")

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestRunCompleteUpgradeExample(t *testing.T) {

	options := setupOptions(t, completeExampleTerraformDir, "slz-vsi-com-upg")

	output, err := options.RunTestUpgrade()

	if !options.UpgradeTestSkipped {
		assert.Nil(t, err, "This should not have errored")
		assert.NotNil(t, output, "Expected some output")
	}
}

func setupFSCloudOptions(t *testing.T, prefix string) *testhelper.TestOptions {
	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:       t,
		TerraformDir:  fsCloudExampleTerraformDir,
		Prefix:        prefix,
		ResourceGroup: resourceGroup,
		Region:        region,
		TerraformVars: map[string]interface{}{
			"skip_iam_authorization_policy": true, // The test account already has got a s2s policy setup that would clash
			"boot_volume_encryption_key":    permanentResources["kp_dedicated_us_south_root_key_crn"],
			"access_tags":                   permanentResources["accessTags"],
		},
	})
	// need to ignore because of a provider issue: https://github.com/IBM-Cloud/terraform-provider-ibm/issues/5527
	options.IgnoreUpdates = testhelper.Exemptions{
		List: []string{
			fmt.Sprintf("module.slz_vsi.module.fscloud_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-a-0-%s\"]", options.Prefix, options.Prefix),
			fmt.Sprintf("module.slz_vsi.module.fscloud_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-b-0-%s\"]", options.Prefix, options.Prefix),
			fmt.Sprintf("module.slz_vsi.module.fscloud_vsi.ibm_is_volume.volume[\"%s-vpc-subnet-c-0-%s\"]", options.Prefix, options.Prefix),
		},
	}
	return options
}

func TestRunFSCloudExample(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	options := setupFSCloudOptions(t, "slz-vsi-fscloud")

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored.")
	assert.NotNil(t, output, "Expected some output")
}

func TestRunExistingSnapshotGroupExample(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	snapGroupId := permanentResources["snapshot_group_au_syd_group_id"]

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:       t,
		TerraformDir:  snapshotExampleTerraformDir,
		Prefix:        "slz-vsi-snap",
		ResourceGroup: resourceGroup,
		Region:        "au-syd", // hardcode due to image requirement
		TerraformVars: map[string]interface{}{
			"access_tags":                   permanentResources["accessTags"],
			"snapshot_consistency_group_id": snapGroupId,
		},
	})

	// Add a post-apply verification
	options.PostApplyHook = verifyVolumeSnapshots

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored.")
	assert.NotNil(t, output, "Expected some output")

}

// Verify that the VSIs and volumes can still be managed after the consistency group they were created from is deleted
func TestRunDeletedSnapshotGroupExample(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	snapshotRegion := "au-syd"
	prefix := fmt.Sprintf("vsi-cg-%s", strings.ToLower(random.UniqueID()))
	tempTerraformDir, copyErr := files.CopyTerraformFolderToTemp("./existing-resources/snapshot-group", prefix)
	require.NoError(t, copyErr, "Failed to copy the snapshot group prerequisite to a temp directory")

	// The VSI, volumes and consistency group that the example is restored from
	snapshotGroupOptions := terraform.WithDefaultRetryableErrors(t, &terraform.Options{
		TerraformDir: tempTerraformDir,
		Vars: map[string]interface{}{
			"prefix":         prefix,
			"region":         snapshotRegion,
			"resource_group": resourceGroup,
			"resource_tags":  common.GetTagsFromTravis(),
		},
		Upgrade: true,
	})
	// Retry, because the snapshots might not be deletable while volumes are still being restored from them
	snapshotGroupOptions.RetryableTerraformErrors[".*[Ss]napshot.*"] = "Snapshot might still be in use by a volume restore"
	snapshotGroupOptions.MaxRetries = 10
	snapshotGroupOptions.TimeBetweenRetries = time.Minute

	// Safety net for failures before the hook runs. It is a no-op if the hook already destroyed the resources.
	defer func() {
		_, destroyErr := terraform.DestroyContextE(t, context.Background(), snapshotGroupOptions)
		assert.NoError(t, destroyErr, "Failed to destroy the snapshot group prerequisite")
	}()

	_, applyErr := terraform.InitAndApplyContextE(t, context.Background(), snapshotGroupOptions)
	require.NoError(t, applyErr, "Failed to create the snapshot group prerequisite")
	snapshotGroupId, outputErr := terraform.OutputContextE(t, context.Background(), snapshotGroupOptions, "snapshot_consistency_group_id")
	require.NoError(t, outputErr, "Failed to get the snapshot group ID")

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:       t,
		TerraformDir:  snapshotExampleTerraformDir,
		Prefix:        "slz-vsi-snap-del",
		ResourceGroup: resourceGroup,
		Region:        snapshotRegion,
		TerraformVars: map[string]interface{}{
			"access_tags":                   permanentResources["accessTags"],
			"snapshot_consistency_group_id": snapshotGroupId,
		},
	})

	// Delete the group and its snapshots after the apply, so that the consistency check and the destroy run without them
	options.PostApplyHook = func(_ *testhelper.TestOptions) error {
		_, destroyErr := terraform.DestroyContextE(t, context.Background(), snapshotGroupOptions)
		return destroyErr
	}

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored.")
	assert.NotNil(t, output, "Expected some output")
}

func verifyVolumeSnapshots(options *testhelper.TestOptions) error {

	if assert.Equal(options.Testing, "examples/snapshot", snapshotExampleTerraformDir) {
		options.Testing.Logf("DEBUG: value of global pr_test variable is: %s", snapshotExampleTerraformDir)
	}

	snapBootId := permanentResources["snapshot_group_au_syd_boot_crn"]
	snapVol1Id := permanentResources["snapshot_group_au_syd_vol1_crn"]
	snapVol2Id := permanentResources["snapshot_group_au_syd_vol2_crn"]

	options.Testing.Log("====== START VERIFY OF SNAPSHOTS ========")

	// get output of last apply
	outputs, outputErr := terraform.OutputAllContextE(options.Testing, context.Background(), options.TerraformOptions)

	if assert.NoErrorf(options.Testing, outputErr, "error getting last terraform apply outputs: %s", outputErr) {
		// first, verify the outputs for snapshot CRNs were correctly used from group
		assert.Equal(options.Testing, snapBootId, outputs["slz_vsi"].(map[string]interface{})["consistency_group_boot_snapshot_crn"])
		// check to make sure that TWO attachment snapshots were configured from group
		if assert.Equal(options.Testing, 2, len(outputs["slz_vsi"].(map[string]interface{})["consistency_group_storage_snapshot_crns"].(map[string]interface{}))) {
			assert.Equal(options.Testing, snapVol1Id, outputs["slz_vsi"].(map[string]interface{})["consistency_group_storage_snapshot_crns"].(map[string]interface{})["vsi-block-1"].(string))
			assert.Equal(options.Testing, snapVol2Id, outputs["slz_vsi"].(map[string]interface{})["consistency_group_storage_snapshot_crns"].(map[string]interface{})["vsi-block-2"].(string))
		}
	}

	options.Testing.Log("====== END VERIFY OF SNAPSHOTS ========")

	return nil
}

func sshPublicKey(t *testing.T) string {
	pubKey, keyErr := common.GenerateSshRsaPublicKey()

	// if error producing key (very unexpected) fail test immediately
	require.NoError(t, keyErr, "SSH Keygen failed, without public ssh key test cannot continue")

	return pubKey
}

func provisionPreReq(t *testing.T, create_vpc bool) (string, *terraform.Options, error) {
	// ------------------------------------------------------------------------------------
	// Provision existing resources first
	// ------------------------------------------------------------------------------------
	prefix := fmt.Sprintf("vpc-%s", strings.ToLower(random.UniqueID()))
	realTerraformDir := "./existing-resources"
	tempTerraformDir, _ := files.CopyTerraformFolderToTemp(realTerraformDir, fmt.Sprintf(prefix+"-%s", strings.ToLower(random.UniqueID())))
	tags := common.GetTagsFromTravis()

	// Verify ibmcloud_api_key variable is set
	checkVariable := "TF_VAR_ibmcloud_api_key"
	val, present := os.LookupEnv(checkVariable)
	require.True(t, present, checkVariable+" environment variable not set")
	require.NotEqual(t, "", val, checkVariable+" environment variable is empty")
	region, _ := testhelper.GetBestVpcRegion(val, "../common-dev-assets/common-go-assets/cloudinfo-region-vpc-gen2-prefs.yaml", "eu-de")

	logger.Log(t, "Tempdir: ", tempTerraformDir)
	existingTerraformOptions := terraform.WithDefaultRetryableErrors(t, &terraform.Options{
		TerraformDir: tempTerraformDir,
		Vars: map[string]interface{}{
			"prefix":        prefix,
			"region":        region,
			"resource_tags": tags,
			"create_vpc":    create_vpc,
		},
		// Set Upgrade to true to ensure latest version of providers and modules are used by terratest.
		// This is the same as setting the -upgrade=true flag with terraform.
		Upgrade: true,
	})

	terraform.WorkspaceSelectOrNewContext(t, context.Background(), existingTerraformOptions, prefix)
	_, existErr := terraform.InitAndApplyContextE(t, context.Background(), existingTerraformOptions)
	if existErr != nil {
		// assert.True(t, existErr == nil, "Init and Apply of temp existing resource failed")
		return "", nil, existErr
	}
	return prefix, existingTerraformOptions, nil
}

// Test the fully-configurable DA with defaults
func TestFullyConfigurable(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	prefix, existingTerraformOptions, existErr := provisionPreReq(t, true)

	if existErr != nil {
		assert.True(t, existErr == nil, "Init and Apply of temp existing resource failed")
	} else {
		// ------------------------------------------------------------------------------------
		// Deploy DA
		// ------------------------------------------------------------------------------------
		options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
			Testing: t,
			Region:  region,
			Prefix:  prefix,
			TarIncludePatterns: []string{
				"*.tf",
				"modules/*/*.tf",
				fullyConfigFlavorDir + "/*.tf",
			},
			TemplateFolder:         fullyConfigFlavorDir,
			Tags:                   []string{"vsi-da-test"},
			DeleteWorkspaceOnFail:  false,
			WaitJobCompleteMinutes: 60,
		})

		options.TerraformVars = []testschematic.TestSchematicTerraformVar{
			{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
			{Name: "existing_resource_group_name", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "resource_group_name"), DataType: "string"},
			{Name: "vsi_resource_tags", Value: options.Tags, DataType: "list(string)"},
			{Name: "vsi_access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
			{Name: "prefix", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "prefix"), DataType: "string"},
			{Name: "existing_vpc_crn", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "vpc_crn"), DataType: "string"},
			{Name: "vsi_subnet_names", Value: terraform.OutputListContext(t, context.Background(), existingTerraformOptions, "subnet_names"), DataType: "list(string)"},
			{Name: "vsi_per_subnet", Value: 2, DataType: "number"},
			{Name: "image_id", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "image_id"), DataType: "string"},
			{Name: "existing_secrets_manager_instance_crn", Value: permanentResources["secretsManagerCRN"], DataType: "string"},
		}
		err := options.RunSchematicTest()
		assert.Nil(t, err, "This should not have errored")
	}

	// Check if "DO_NOT_DESTROY_ON_FAILURE" is set
	envVal, _ := os.LookupEnv("DO_NOT_DESTROY_ON_FAILURE")
	// Destroy the temporary existing resources if required
	if t.Failed() && strings.ToLower(envVal) == "true" {
		fmt.Println("Terratest failed. Debug the test and delete resources manually.")
	} else {
		logger.Log(t, "START: Destroy (prereq resources)")
		terraform.DestroyContext(t, context.Background(), existingTerraformOptions)
		terraform.WorkspaceDeleteContext(t, context.Background(), existingTerraformOptions, prefix)
		logger.Log(t, "END: Destroy (prereq resources)")
	}
}

// Test the fully-configurable DA using existing KMS key
func TestExistingKeyFullyConfigurable(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	sshPublicKey := sshPublicKey(t)

	prefix, existingTerraformOptions, existErr := provisionPreReq(t, true)

	if existErr != nil {
		assert.True(t, existErr == nil, "Init and Apply of temp existing resource failed")
	} else {
		// ------------------------------------------------------------------------------------
		// Deploy DA
		// ------------------------------------------------------------------------------------
		options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
			Testing: t,
			Region:  region,
			Prefix:  prefix,
			TarIncludePatterns: []string{
				"*.tf",
				"modules/*/*.tf",
				fullyConfigFlavorDir + "/*.tf",
			},
			TemplateFolder:         fullyConfigFlavorDir,
			Tags:                   []string{"vsi-da-test"},
			DeleteWorkspaceOnFail:  false,
			WaitJobCompleteMinutes: 60,
		})

		options.TerraformVars = []testschematic.TestSchematicTerraformVar{
			{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
			{Name: "existing_resource_group_name", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "resource_group_name"), DataType: "string"},
			{Name: "vsi_resource_tags", Value: options.Tags, DataType: "list(string)"},
			{Name: "vsi_access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
			{Name: "prefix", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "prefix"), DataType: "string"},
			{Name: "existing_vpc_crn", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "vpc_crn"), DataType: "string"},
			{Name: "vsi_subnet_names", Value: terraform.OutputListContext(t, context.Background(), existingTerraformOptions, "subnet_names"), DataType: "list(string)"},
			{Name: "vsi_per_subnet", Value: 2, DataType: "number"},
			{Name: "image_id", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "image_id"), DataType: "string"},
			{Name: "existing_boot_volume_kms_key_crn", Value: permanentResources["hpcs_eufr2_root_key_crn"], DataType: "string"},
			{Name: "kms_encryption_enabled_boot_volume", Value: true, DataType: "bool"},
			{Name: "auto_generate_ssh_key", Value: false, DataType: "bool"},
			{Name: "ssh_public_keys", Value: []string{sshPublicKey}, DataType: "list(string)"},
		}
		err := options.RunSchematicTest()
		assert.Nil(t, err, "This should not have errored")
	}

	// Check if "DO_NOT_DESTROY_ON_FAILURE" is set
	envVal, _ := os.LookupEnv("DO_NOT_DESTROY_ON_FAILURE")
	// Destroy the temporary existing resources if required
	if t.Failed() && strings.ToLower(envVal) == "true" {
		fmt.Println("Terratest failed. Debug the test and delete resources manually.")
	} else {
		logger.Log(t, "START: Destroy (prereq resources)")
		terraform.DestroyContext(t, context.Background(), existingTerraformOptions)
		terraform.WorkspaceDeleteContext(t, context.Background(), existingTerraformOptions, prefix)
		logger.Log(t, "END: Destroy (prereq resources)")
	}
}

// Run upgrade test on fully-configurable variation
func TestUpgradeFullyConfigurable(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	prefix, existingTerraformOptions, existErr := provisionPreReq(t, true)

	if existErr != nil {
		assert.True(t, existErr == nil, "Init and Apply of temp existing resource failed")
	} else {
		// ------------------------------------------------------------------------------------
		// Deploy DA
		// ------------------------------------------------------------------------------------
		options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
			Testing: t,
			Region:  region,
			Prefix:  prefix,
			TarIncludePatterns: []string{
				"*.tf",
				"modules/*/*.tf",
				fullyConfigFlavorDir + "/*.tf",
			},
			TemplateFolder:             fullyConfigFlavorDir,
			Tags:                       []string{"vsi-da-test"},
			DeleteWorkspaceOnFail:      false,
			WaitJobCompleteMinutes:     60,
			CheckApplyResultForUpgrade: true,
		})

		options.TerraformVars = []testschematic.TestSchematicTerraformVar{
			{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
			{Name: "existing_resource_group_name", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "resource_group_name"), DataType: "string"},
			{Name: "vsi_resource_tags", Value: options.Tags, DataType: "list(string)"},
			{Name: "vsi_access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
			{Name: "prefix", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "prefix"), DataType: "string"},
			{Name: "existing_vpc_crn", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "vpc_crn"), DataType: "string"},
			{Name: "vsi_subnet_names", Value: terraform.OutputListContext(t, context.Background(), existingTerraformOptions, "subnet_names"), DataType: "list(string)"},
			{Name: "vsi_per_subnet", Value: 2, DataType: "number"},
			{Name: "image_id", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "image_id"), DataType: "string"},
			{Name: "existing_secrets_manager_instance_crn", Value: permanentResources["secretsManagerCRN"], DataType: "string"},
			{Name: "kms_encryption_enabled_boot_volume", Value: true, DataType: "bool"},
			{Name: "existing_kms_instance_crn", Value: permanentResources["kp_dedicated_us_south_crn"], DataType: "string"},
		}
		err := options.RunSchematicUpgradeTest()
		assert.Nil(t, err, "This should not have errored")
	}

	// Check if "DO_NOT_DESTROY_ON_FAILURE" is set
	envVal, _ := os.LookupEnv("DO_NOT_DESTROY_ON_FAILURE")
	// Destroy the temporary existing resources if required
	if t.Failed() && strings.ToLower(envVal) == "true" {
		fmt.Println("Terratest failed. Debug the test and delete resources manually.")
	} else {
		logger.Log(t, "START: Destroy (prereq resources)")
		terraform.DestroyContext(t, context.Background(), existingTerraformOptions)
		terraform.WorkspaceDeleteContext(t, context.Background(), existingTerraformOptions, prefix)
		logger.Log(t, "END: Destroy (prereq resources)")
	}
}

// This test will include TWO calls to the VSI module on the same VPC and subnets.
// To plug a test gap where we found that the module prefix was not used to name some resources
// and if deployed to same subnets would have duplicate names.
func TestRunMultiProfileExample(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:       t,
		TerraformDir:  multiModuleOneVpcTerraformDir,
		Prefix:        "slz-vsi-mp",
		ResourceGroup: resourceGroup,
		Region:        region,
		TerraformVars: map[string]interface{}{
			"access_tags": permanentResources["accessTags"],
		},
	})

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestQuickstartDefaultConfigSchematics(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
		Testing: t,
		Prefix:  "vsi-qs",
		TarIncludePatterns: []string{
			"*.tf",
			quickStartConfigFlavorDir + "/*.tf",
		},
		TemplateFolder:         quickStartConfigFlavorDir,
		Tags:                   []string{"vsi-qs"},
		DeleteWorkspaceOnFail:  true,
		WaitJobCompleteMinutes: 60,
	})

	options.TerraformVars = []testschematic.TestSchematicTerraformVar{
		{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
		{Name: "resource_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
		{Name: "prefix", Value: options.Prefix, DataType: "string"},
	}
	err := options.RunSchematicTest()
	assert.Nil(t, err, "This should not have errored")
}

func TestQuickstartDefaultConfigUpgradeSchematics(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
		Testing: t,
		Prefix:  "vsi-qs-upg",
		TarIncludePatterns: []string{
			"*.tf",
			quickStartConfigFlavorDir + "/*.tf",
		},
		TemplateFolder:         quickStartConfigFlavorDir,
		Tags:                   []string{"vsi-qs"},
		DeleteWorkspaceOnFail:  true,
		WaitJobCompleteMinutes: 60,
	})

	options.TerraformVars = []testschematic.TestSchematicTerraformVar{
		{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
		{Name: "resource_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
		{Name: "prefix", Value: options.Prefix, DataType: "string"},
	}
	err := options.RunSchematicUpgradeTest()
	if !options.UpgradeTestSkipped {
		assert.Nil(t, err, "This should not have errored")
	}
}

func TestQuickstartExistingConfigSchematics(t *testing.T) {
	t.Parallel()
	acquireTestSlot()
	defer releaseTestSlot()

	prefix, existingTerraformOptions, existErr := provisionPreReq(t, true)

	if existErr != nil {
		assert.True(t, existErr == nil, "Init and Apply of temp existing resource failed")
	} else {
		// ------------------------------------------------------------------------------------
		// Deploy DA
		// ------------------------------------------------------------------------------------
		options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
			Testing: t,
			Prefix:  prefix,
			TarIncludePatterns: []string{
				"*.tf",
				quickStartConfigFlavorDir + "/*.tf",
			},
			TemplateFolder:         quickStartConfigFlavorDir,
			Tags:                   []string{"vsi-qs-da"},
			DeleteWorkspaceOnFail:  false,
			WaitJobCompleteMinutes: 60,
		})

		options.TerraformVars = []testschematic.TestSchematicTerraformVar{
			{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
			{Name: "resource_tags", Value: options.Tags, DataType: "list(string)"},
			{Name: "access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
			{Name: "prefix", Value: options.Prefix, DataType: "string"},
			{Name: "existing_vpc_crn", Value: terraform.OutputContext(t, context.Background(), existingTerraformOptions, "vpc_crn"), DataType: "string"},
		}
		err := options.RunSchematicTest()
		assert.Nil(t, err, "This should not have errored")
	}

	// Check if "DO_NOT_DESTROY_ON_FAILURE" is set
	envVal, _ := os.LookupEnv("DO_NOT_DESTROY_ON_FAILURE")
	// Destroy the temporary existing resources if required
	if t.Failed() && strings.ToLower(envVal) == "true" {
		fmt.Println("Terratest failed. Debug the test and delete resources manually.")
	} else {
		logger.Log(t, "START: Destroy (prereq resources)")
		terraform.DestroyContext(t, context.Background(), existingTerraformOptions)
		terraform.WorkspaceDeleteContext(t, context.Background(), existingTerraformOptions, prefix)
		logger.Log(t, "END: Destroy (prereq resources)")
	}
}
