##############################################################################
# Snapshot Consistency Group
#
# If a consistency group id is supplied, determine volume snapshots to use
# by looking at details/service_tags of the snapshots that belong to the group,
# and map those snapshots to their appropriate volumes.
#
# NOTE: any snapshot_id that is specifically set in any input variables will
#       take precedence over the consistency group snapshots
##############################################################################

# Look up the snapshots by filtering on the group id, instead of reading the group itself, because the filter returns an
# empty list (and not an error) if the group no longer exists.
data "ibm_is_snapshots" "snapshots_from_group" {
  count                         = var.snapshot_consistency_group_id != null ? 1 : 0
  snapshot_consistency_group_id = var.snapshot_consistency_group_id
}

# Record the snapshots that were found when the group id was first used, so that the VSIs and volumes do not depend on the
# group after they are created. The snapshots are only looked up again if a different group id is supplied.
resource "terraform_data" "consistency_group_snapshots" {
  count            = var.snapshot_consistency_group_id != null ? 1 : 0
  triggers_replace = var.snapshot_consistency_group_id
  input = [
    for snap in data.ibm_is_snapshots.snapshots_from_group[0].snapshots : {
      crn          = snap.crn
      bootable     = snap.bootable
      service_tags = snap.service_tags != null ? snap.service_tags : []
    }
  ]

  lifecycle {
    ignore_changes = [input]
  }
}

locals {
  # NOTE: use `input` and not `output`, because `output` is unknown in the plan that creates the resource, which would force
  # the replacement of existing volumes and VSIs.
  consistency_group_snapshots = flatten(terraform_data.consistency_group_snapshots[*].input)

  # false if a group id is supplied but no snapshots were found when it was first used. Stays true if the group is deleted later.
  consistency_group_valid = var.snapshot_consistency_group_id == null || length(local.consistency_group_snapshots) > 0

  # find the bootable snapshot by service tag, looking always for index 0, if it doesn't exist then no snapshot for boot volume (null)
  consistency_group_boot_snapshots    = [for snap in local.consistency_group_snapshots : snap if contains(snap.service_tags, "is.instance:attachment_index_0") && snap.bootable]
  consistency_group_boot_snapshot_crn = one(local.consistency_group_boot_snapshots[*].crn)

  # loop through desired additional block volumes, and see if snapshot in group exists by looking at service tag and index, starting at _1
  consistency_group_snapshot_to_volume_map = {
    for idx, volume in var.block_storage_volumes :
    volume.name => one([for snap in local.consistency_group_snapshots : snap.crn if contains(snap.service_tags, format("%s%s", "is.instance:attachment_index_", tostring(idx + 1)))])
  }
}
