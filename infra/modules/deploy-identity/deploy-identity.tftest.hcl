# deploy-identity.tftest.hcl — behavioural assertions with no credential
# and no state (research.md R2), covering the properties T036 names:
#
#   1. the subject condition's LITERAL value, composed from inputs
#      (dev_fixture), with different_repo_control as the paired,
#      non-vacuity control (acceptance-criteria-non-vacuity): if the
#      assertion below matched a constant instead of following
#      var.github_repository, dev_fixture would still pass but
#      different_repo_control would fail, because it expects a
#      DIFFERENT literal string for a different input.
#   2. no "*" anywhere in the subject value itself, on the same two
#      fixtures, paired with wildcard_repository_rejected — a THIRD run
#      proving the module's OWN `validation` block (variables.tf) rejects
#      a wildcard repository input outright, so that rejection is the
#      module's, not this test file's.
#   3. the permission boundary, asserted on BOTH halves and on BOTH
#      fixtures (dev_fixture AND prod_fixture_control — not dev_fixture
#      alone, because DecryptDeployParameters only renders under prod's
#      inputs, kms_key_arn != null, and would otherwise carry zero
#      boundary coverage): the six capabilities a deploy needs ARE
#      present among the Allow statements' actions, and
#      lambda:UpdateFunctionConfiguration, sts:AssumeRole, every iam:
#      action, and — the general form, since a literal denylist cannot
#      catch a service wildcard such as "lambda:*" or "kms:*" — any Allow
#      action containing "*" anywhere, are NOT. The positive half is what
#      makes the negative half meaningful (an assertion over an empty
#      action list would otherwise pass vacuously). A fifth check, same
#      flatten/regexall shape, runs over every Allow statement's
#      `Resource` instead of its `Action`, on both fixtures: no Resource
#      value may be exactly "*" (T035's "scoped to an input-provided ARN"
#      requirement — previously a grep-only backstop, now a run). A SIXTH
#      check, also on both fixtures, asserts every Allow action is a
#      MEMBER of a ten-entry allowlist (WP13) — this is the check that
#      closes additive, non-wildcard escalation (e.g. appending
#      kms:ScheduleKeyDeletion or s3:PutBucketPolicy to a statement that
#      already grants a required action), which the
#      positive/negative/wildcard checks above do not catch, because the
#      required action they look for is still present and the added one
#      matches none of their literals or patterns. The allowlist is
#      declared exactly once, in the file-level `variables` block below
#      (`var.deploy_action_allowlist`) — not re-typed inside either run
#      block — so dev_fixture's and prod_fixture_control's membership
#      checks read the SAME value rather than two independently-typed
#      copies: there is one array for a future editor to update, and no
#      second copy that could silently drift out of step while the suite
#      stays green (round 1 review: the two run-block copies this
#      allowlist used to carry were byte-identical, so coverage was
#      correct, but the file-level claim that it was "declared once" was
#      not — this is what makes it true). This allowlist covers only
#      `aws_iam_role_policy.deploy`'s own inline policy; the trust
#      policy's `GitHubOIDC` statement (`aws_iam_role.deploy.assume_role_policy`)
#      is a different document in a different namespace (sts, not
#      lambda/ssm/s3/cloudfront/kms) and is deliberately not folded into
#      this allowlist — its own `Action` is already pinned exactly by
#      property 5 above, on both fixtures.
#   4. prod_fixture_control is the paired control for the OIDC
#      create-or-consume switch (T033) and the two extra policy
#      statements that are conditional on an input (kms:Decrypt,
#      DenyStateBucket): it sets create_oidc_provider = true,
#      github_environment + allowed_tag_ref_pattern (prod's shape) and
#      supplies both optional ARNs, so this file proves both the
#      "on" and the "off" shape of every conditional in this module, not
#      only one — and, per property 3 above, carries the full boundary
#      check set too, since it is the only run where DecryptDeployParameters
#      renders at all.
#   5. the trust policy statement's own `Action` (must be exactly
#      sts:AssumeRoleWithWebIdentity — no other action would let a
#      federated principal actually assume the role) and its `Principal`
#      (must be `Federated = <the OIDC provider's own ARN>`, not a
#      wildcard or an unrelated ARN — this is the field an assume-role
#      trust policy uses to pin WHO is trusted; it has no `Resource`
#      element at all, since the resource being protected is the role
#      itself, implicit in the policy's attachment). Without these, a
#      `Principal = "*"` or a different `Action` edit would stay green
#      under every assertion above, since none of them inspects anything
#      but the Condition.
#   6. the trust policy's own STATEMENT COUNT (must be exactly one), on
#      both fixtures — property 5 above indexes straight into
#      `Statement[0]` without ever checking how many elements that list
#      has, so a second statement appended to `assume_role_policy` (e.g.
#      a new `Principal = "*"` statement, the same additive-escalation
#      class as the allowlist above, one document over) would stay
#      invisible to every check in this file: `Statement[0]` would still
#      be the original, correct statement, and nothing here ever looks at
#      `Statement[1]`.
#
# NOT asserted by any run here, and not claimed to be: that no IAM user
# resource and no IAM access key resource exists ANYWHERE in this module
# (T036 step 5's "no long-lived credential" property). `terraform test`
# plans the module's own declared configuration; it has no construct for
# "is there a resource of this type anywhere in this directory", and
# this module declares neither resource type at all — there is nothing
# to reference and assert against, in either direction. The same
# structural-absence limitation is settled the same way by
# infra/modules/site/dns.tf's header (a different absence claim, same
# "terraform test has no construct for this" reasoning) and by
# infra/modules/cost's README.md:148-153 and cost.tftest.hcl:86-91 (the
# same grep-backstop pattern, for that module's own absence claim). The
# real backstop for THIS property is the grep command this module's Test
# Strategy names and code review — not a run in this file.
#
# Mocked values are obviously fake ("example-owner/example-repo", the
# reserved 000000000000 account id, "other-owner/other-repo") so this
# file carries nothing private (C-005).

mock_provider "aws" {}

# The ten-action allowlist (WP13's "property 3" SIXTH check, header
# above) — declared exactly ONCE, here, and nowhere else in this file.
# This is a file-level `variables` block value, not a module input: it
# is never referenced by `variables.tf`, never forwarded into either
# run's own `variables` block below, and `terraform test` does not
# require every file-level variable to correspond to one the module
# declares — it is simply part of this file's own expression namespace,
# available as `var.deploy_action_allowlist` inside any run's `assert`
# condition (verified: a value declared only here, that the module never
# reads, plans and asserts cleanly). Both dev_fixture's and
# prod_fixture_control's membership checks read this SAME list — one
# entry per capability `iam.tf` grants (verified against `iam.tf` itself,
# not assumed) — so there is nothing left to re-type per run block, and
# nothing that could drift between two copies, because there is only one:
variables {
  deploy_action_allowlist = [
    "lambda:UpdateFunctionCode",     # ShipFunctionCode: deploy new code
    "lambda:PublishVersion",         # ShipFunctionCode: publish the deployed version
    "lambda:GetFunction",            # ShipFunctionCode: read back state before CDN invalidation
    "ssm:GetParameter",              # ReadDeployParameters: read the migration DB URL
    "ssm:GetParameters",             # ReadDeployParameters: batch form of the same read
    "s3:PutObject",                  # UploadSiteObjects: write a site object
    "s3:DeleteObject",               # UploadSiteObjects: remove a stale site object
    "s3:ListBucket",                 # ListSiteBucket: list the site bucket itself
    "cloudfront:CreateInvalidation", # InvalidateSiteDistribution: bust the CDN cache
    "kms:Decrypt",                   # DecryptDeployParameters: decrypt the SecureString — renders ONLY under prod_fixture_control's inputs (kms_key_arn != null), which is why that run is this entry's sole coverage
  ]
}

# --- dev: representative inputs, consuming the OIDC provider ---------------
run "dev_fixture" {
  command = plan

  variables {
    name_prefix          = "tl-dev"
    tags                 = { environment = "dev", mission = "v0-07-aws-deployment" }
    create_oidc_provider = false
    github_repository    = "example-owner/example-repo"
    deploy_ref           = "refs/heads/main"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    site_bucket_arn                   = "arn:aws:s3:::tl-dev-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  }

  override_data {
    target = data.aws_iam_openid_connect_provider.github[0]
    values = { arn = "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com" }
  }

  # --- create-or-consume switch (T033) ---
  assert {
    condition     = length(aws_iam_openid_connect_provider.github) == 0
    error_message = "dev (create_oidc_provider = false) must not create a second account-wide OIDC provider"
  }
  assert {
    condition     = output.oidc_provider_arn == "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com"
    error_message = "dev must resolve oidc_provider_arn from the looked-up data source, not create its own"
  }

  # --- property 1: the subject condition's literal, input-composed value ---
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"] == "repo:example-owner/example-repo:ref:refs/heads/main"
    error_message = "dev's subject must equal repo:<github_repository>:ref:<deploy_ref>, composed from inputs"
  }
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:aud"] == "sts.amazonaws.com"
    error_message = "the audience condition must pin sts.amazonaws.com"
  }

  # --- property 2: no "*" in the subject value itself ---
  assert {
    condition     = !strcontains(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"], "*")
    error_message = "the subject condition must contain no wildcard — a wildcard here would let any branch or fork assume the role"
  }
  # dev has no tag pattern: no StringLike operator at all in this Condition.
  assert {
    condition     = !contains(keys(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition), "StringLike")
    error_message = "dev's condition must carry no StringLike operator — it pins an exact ref, not a pattern"
  }

  # --- property 5: the trust statement's own Action and Principal, not
  # only its Condition — without these, an edit widening the Action or
  # the Principal would stay green under every assertion above.
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Action == "sts:AssumeRoleWithWebIdentity"
    error_message = "the trust statement's Action must be exactly sts:AssumeRoleWithWebIdentity"
  }
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Principal.Federated == "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com"
    error_message = "the trust statement's Principal must be federated to this module's own OIDC provider ARN, not a wildcard or an unrelated ARN"
  }

  # --- property 6 (WP13): pin the trust policy's own statement count.
  # Every assertion above indexes straight into Statement[0] and never
  # once asks how many elements that list has — so a second Statement
  # appended to assume_role_policy (e.g. a new Allow with
  # Principal = "*", the same additive-escalation class the allowlist
  # above closes for the inline policy, one document over) would leave
  # Statement[0] exactly as it was and stay invisible to every check
  # above, since none of them ever looks at Statement[1]. Reproduced: a
  # second statement injected into main.tf left this suite green before
  # this assertion existed.
  assert {
    condition     = length(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement) == 1
    error_message = "the trust policy must carry exactly one Statement — a second statement would bypass every Statement[0]-indexed assertion above"
  }

  # --- v0-42: the deploy ships airank's code too, to exactly that function ---
  assert {
    condition = [for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Resource if s.Sid == "ShipFunctionCode"][0] == [
      "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api",
      "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp",
      "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest",
      "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats",
      "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank",
    ]
    error_message = "ShipFunctionCode must name exactly the api, mcp, ingest, sitestats and airank function ARNs (no wildcard, no other function)"
  }

  # --- property 3: the permission boundary, both halves on the same fixture ---
  #
  # `flatten([s.Action])`, not `s.Action` directly: every Allow statement's
  # Action is a list here, but DenyStateBucket's own Action is the bare
  # string "s3:*" (iam.tf), and the ternary below must return the SAME
  # type on every element of this for-expression whether or not the
  # Effect == "Allow" branch is the one actually taken for that element
  # — wrapping in flatten([...]) turns a bare string or an existing list
  # into a list either way, the same normalization the Resource loop
  # below needs for the same reason, over the opposite field.
  #
  # "s3:ListBucket" (ListSiteBucket's own action) was added to this list
  # during the round-3 enumeration: with only five required capabilities,
  # ListSiteBucket's action carried no specific coverage at all — neither
  # the forbidden-two list, the ^iam: loop nor the wildcard loop below
  # would catch it being swapped for a different, non-wildcard, s3 action
  # (e.g. "s3:GetObject", a real escalation on a bucket-level statement).
  # Reproduced against this exact fixture: that swap left the suite at 4
  # passed / 0 failed before this line was added.
  assert {
    condition = alltrue([
      for required in [
        "lambda:UpdateFunctionCode",
        "lambda:PublishVersion",
        "ssm:GetParameter",
        "s3:PutObject",
        "cloudfront:CreateInvalidation",
        "s3:ListBucket",
      ] :
      contains(
        flatten([
          for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
        ]),
        required
      )
    ])
    error_message = "the policy must grant all six capabilities a deploy needs: update, publish, read ssm, upload site, list bucket, invalidate — the positive half, without which the negative assertion below would pass vacuously"
  }
  assert {
    condition = alltrue([
      for forbidden in [
        "lambda:UpdateFunctionConfiguration",
        "sts:AssumeRole",
      ] :
      !contains(
        flatten([
          for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
        ]),
        forbidden
      )
    ])
    error_message = "the policy must grant neither lambda:UpdateFunctionConfiguration (Terraform's job, not a deploy's — FR-016) nor sts:AssumeRole"
  }
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : length(regexall("^iam:", action)) == 0
    ])
    error_message = "no Allow statement may grant any iam: action (T035 step 3)"
  }
  # The general form that a literal denylist cannot catch: a service
  # wildcard such as "lambda:*" is not equal to any of the four literal
  # strings above, so a four-literal `contains()` check stays green when
  # it is added — reproduced against this exact fixture during review
  # (adding "lambda:*" to the ShipFunctionCode statement left the old
  # four-literal assertion passing, because "lambda:*" grants
  # lambda:UpdateFunctionConfiguration, lambda:DeleteFunction and
  # lambda:AddPermission without ever appearing as one of those literal
  # strings itself). This assertion instead rejects any Allow action
  # whose string contains "*" anywhere, over Allow statements only (never
  # DenyStateBucket's own s3:* below, which is a Deny, not an Allow, and
  # exists specifically to reduce access) — the same regex-over-the-
  # string shape as the ^iam: loop above, which is what makes that loop
  # redden on iam:PassRole while a literal list of forbidden actions
  # would not.
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : length(regexall("\\*", action)) == 0
    ])
    error_message = "no Allow statement may grant any action containing a wildcard (e.g. lambda:*, iam:*, s3:*) — a service wildcard grants every action under that service, including ones this role must never have (T035 step 2, T036 criterion 4)"
  }
  # Same shape as the action loop above, over Resource instead of Action
  # (T035's "scoped to an input-provided ARN, never *" requirement) —
  # a Resource can be a single string or a list depending on the
  # statement, so flatten() is what turns both shapes into one list of
  # literals to check. Effect == "Allow" only, for the same reason as
  # every loop above: DenyStateBucket's own Resource list is a Deny
  # statement's, not an Allow's, and is correctly out of scope here.
  assert {
    condition = alltrue([
      for resource_value in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Resource]) : []
      ]) : resource_value != "*"
    ])
    error_message = "no Allow statement may grant access to Resource = \"*\" — every Allow statement must be scoped to an input-provided ARN (T035)"
  }

  # --- property 3, round 4: the allowlist, closing the class WP08's third
  # reviewer deliberately left open rather than instance-patching.
  #
  # The required-action loop above checks that each of six required actions
  # is PRESENT; it says nothing about what ELSE is there. That gap is why
  # neither it, the forbidden-literal loop, the ^iam: loop nor the wildcard
  # loop reddened on either of WP08's two residual, reproduced mutations —
  # both ADDITIVE and non-wildcard, so none of the four existing loops has a
  # reason to object:
  #   - Action = ["kms:Decrypt", "kms:ScheduleKeyDeletion"]  -> 4 passed / 0 failed
  #   - Action = ["s3:PutObject", "s3:PutBucketPolicy"]      -> 4 passed / 0 failed
  # (kms:Decrypt only renders here under prod's inputs — see
  # prod_fixture_control's copy of this same assertion below, which is the
  # ONLY run where that first mutation is even reachable.)
  #
  # This assertion instead checks membership in the OTHER direction: every
  # action anywhere in an Allow statement must belong to the set in
  # var.deploy_action_allowlist (declared exactly once, above the first
  # run block — WP13 round 2 — verified against iam.tf's own Statement
  # list rather than this work package's prompt, the two agreed; had they
  # not, iam.tf would win), so an addition that is neither a literal
  # match for a required action nor a recognized wildcard still reddens:
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : contains(var.deploy_action_allowlist, action)
    ])
    error_message = "every Allow action must be a member of the ten-action allowlist (T035's capabilities) — an action present in a statement but absent from this list is an addition the required/forbidden/wildcard/^iam: loops above cannot see, because the required action they check for is still there and the added one matches none of their literals or patterns"
  }

  # --- no KMS and no state-bucket Deny when the inputs are null ---
  assert {
    condition     = !contains([for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Sid], "DecryptDeployParameters")
    error_message = "no kms:Decrypt statement must exist when kms_key_arn is null"
  }
  assert {
    condition     = !contains([for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Sid], "DenyStateBucket")
    error_message = "no state-bucket Deny must exist when state_bucket_arn is null"
  }
}

# --- non-vacuity control: a different repository must change the subject ---
run "different_repo_control" {
  command = plan

  variables {
    name_prefix          = "tl-dev"
    tags                 = { environment = "dev", mission = "v0-07-aws-deployment" }
    create_oidc_provider = false
    github_repository    = "other-owner/other-repo"
    deploy_ref           = "refs/heads/main"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    site_bucket_arn                   = "arn:aws:s3:::tl-dev-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  }

  override_data {
    target = data.aws_iam_openid_connect_provider.github[0]
    values = { arn = "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com" }
  }

  # The ONLY input that changed from dev_fixture is github_repository.
  # If main.tf hardcoded "example-owner/example-repo" instead of reading
  # var.github_repository, dev_fixture's assertion would still pass and
  # this one would fail — that is what makes this run a real control
  # rather than a duplicate of dev_fixture.
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"] == "repo:other-owner/other-repo:ref:refs/heads/main"
    error_message = "the subject must follow var.github_repository, not match a constant from a different fixture"
  }
}

# --- GitHub's immutable subject form is pinned exactly ----------------------
# A repository with use_immutable_subject on sends
# repo:<owner>@<owner-id>/<repo>@<repo-id>:ref:<ref> as its sub claim. The
# plain-name subject never matches it, and every AssumeRoleWithWebIdentity
# is refused.
run "immutable_repository_subject" {
  command = plan

  variables {
    name_prefix          = "tl-dev"
    tags                 = { environment = "dev", mission = "v0-07-aws-deployment" }
    create_oidc_provider = false
    github_repository    = "example-owner@1234567/example-repo@7654321"
    deploy_ref           = "refs/heads/main"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    site_bucket_arn                   = "arn:aws:s3:::tl-dev-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  }

  override_data {
    target = data.aws_iam_openid_connect_provider.github[0]
    values = { arn = "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com" }
  }

  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"] == "repo:example-owner@1234567/example-repo@7654321:ref:refs/heads/main"
    error_message = "the immutable repository form must reach the subject unchanged"
  }
}

# --- an id is digits only: a wildcard id is still rejected -----------------
run "wildcard_repository_id_rejected" {
  command = plan

  variables {
    name_prefix          = "tl-dev"
    tags                 = { environment = "dev", mission = "v0-07-aws-deployment" }
    create_oidc_provider = false
    github_repository    = "example-owner@1234567/example-repo@*"
    deploy_ref           = "refs/heads/main"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    site_bucket_arn                   = "arn:aws:s3:::tl-dev-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  }

  expect_failures = [
    var.github_repository,
  ]
}

# --- the module's own validation rejects a wildcard repository input -------
run "wildcard_repository_rejected" {
  command = plan

  variables {
    name_prefix          = "tl-dev"
    tags                 = { environment = "dev", mission = "v0-07-aws-deployment" }
    create_oidc_provider = false
    github_repository    = "example-owner/*"
    deploy_ref           = "refs/heads/main"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    site_bucket_arn                   = "arn:aws:s3:::tl-dev-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  }

  # Rejected by variables.tf's own `validation` block on github_repository
  # (T036 step 3) — this is the module's rejection, not a test assertion
  # pattern-matching the input itself.
  expect_failures = [
    var.github_repository,
  ]
}

# --- prod: creates the OIDC provider; environment + tag-pattern subject,
# and both optional policy statements (KMS, state-bucket deny) present ----
run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix             = "tl-prod"
    tags                    = { environment = "prod", mission = "v0-07-aws-deployment" }
    create_oidc_provider    = true
    github_repository       = "example-owner/example-repo"
    github_environment      = "production"
    allowed_tag_ref_pattern = "refs/tags/v*"

    api_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-prod-api"
    mcp_function_arn                  = "arn:aws:lambda:us-east-2:000000000000:function:tl-prod-mcp"
    ingest_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-prod-ingest"
    sitestats_function_arn            = "arn:aws:lambda:us-east-2:000000000000:function:tl-prod-sitestats"
    airank_function_arn               = "arn:aws:lambda:us-east-2:000000000000:function:tl-prod-airank"
    database_url_direct_parameter_arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/prod/database_url_direct"
    kms_key_arn                       = "arn:aws:kms:us-east-2:000000000000:key/11111111-1111-1111-1111-111111111111"
    site_bucket_arn                   = "arn:aws:s3:::tl-prod-site"
    distribution_arn                  = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6PRODEXMP"
    state_bucket_arn                  = "arn:aws:s3:::tl-techlatam-terraform-state"
  }

  # A newly-created resource's own computed attributes (here, the OIDC
  # provider's arn) are not yet known during a plan-only run even under
  # mock_provider — the same reason infra/modules/auth's
  # prod_fixture_control overrides aws_acm_certificate.custom_domain's
  # arn with override_during = plan.
  override_resource {
    target          = aws_iam_openid_connect_provider.github[0]
    override_during = plan
    values = {
      arn = "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com"
    }
  }

  # --- create-or-consume switch (T033), the inverse of dev_fixture's ---
  assert {
    condition     = length(aws_iam_openid_connect_provider.github) == 1
    error_message = "prod (create_oidc_provider = true) must create the account-wide OIDC provider"
  }
  assert {
    condition     = length(data.aws_iam_openid_connect_provider.github) == 0
    error_message = "prod must not also look the provider up by data source — it is the one creating it"
  }

  # --- the environment-based subject shape, and the separate ref pattern ---
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"] == "repo:example-owner/example-repo:environment:production"
    error_message = "prod's subject must be the environment-based shape — repo:<repo>:environment:<github_environment> — not a ref-based subject, so the approval gate is part of the identity (main.tf's \"The subject condition\" section)"
  }
  assert {
    condition     = !strcontains(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringEquals["token.actions.githubusercontent.com:sub"], "*")
    error_message = "prod's subject value itself must contain no wildcard — the wildcard-bearing tag pattern lives on the separate ref claim, not here"
  }
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Condition.StringLike["token.actions.githubusercontent.com:ref"] == "refs/tags/v*"
    error_message = "prod's ref claim condition must carry the configured tag pattern"
  }

  # --- property 5 (prod side): same Action/Principal check, against the
  # resource prod itself creates rather than the data source dev looks up.
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Action == "sts:AssumeRoleWithWebIdentity"
    error_message = "the trust statement's Action must be exactly sts:AssumeRoleWithWebIdentity"
  }
  assert {
    condition     = jsondecode(aws_iam_role.deploy.assume_role_policy).Statement[0].Principal.Federated == "arn:aws:iam::000000000000:oidc-provider/token.actions.githubusercontent.com"
    error_message = "the trust statement's Principal must be federated to this module's own OIDC provider ARN, not a wildcard or an unrelated ARN"
  }

  # --- property 6 (WP13, prod side): same statement-count pin as
  # dev_fixture's copy above, run again here because prod's own
  # assume_role_policy is a resource prod itself creates, not the one
  # dev looks up — a second statement injected on prod's side alone
  # would stay invisible to dev_fixture's copy of this same check.
  assert {
    condition     = length(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement) == 1
    error_message = "the trust policy must carry exactly one Statement — a second statement would bypass every Statement[0]-indexed assertion above"
  }

  # --- property 3 (prod side): the same boundary checks as dev_fixture,
  # run again here because prod_fixture_control is the ONLY run where
  # DecryptDeployParameters renders (kms_key_arn is null in dev_fixture)
  # — without this duplication that statement would carry zero boundary
  # coverage, in either direction, on either of its two fields.
  # Reproduced during review: with these checks absent, substituting
  # Action = ["kms:*"] for DecryptDeployParameters left the suite at 4
  # passed / 0 failed.
  assert {
    condition = alltrue([
      for required in [
        "lambda:UpdateFunctionCode",
        "lambda:PublishVersion",
        "ssm:GetParameter",
        "s3:PutObject",
        "cloudfront:CreateInvalidation",
        "s3:ListBucket",
      ] :
      contains(
        flatten([
          for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
        ]),
        required
      )
    ])
    error_message = "prod's policy must grant all six capabilities a deploy needs: update, publish, read ssm, upload site, list bucket, invalidate"
  }
  assert {
    condition = alltrue([
      for forbidden in [
        "lambda:UpdateFunctionConfiguration",
        "sts:AssumeRole",
      ] :
      !contains(
        flatten([
          for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
        ]),
        forbidden
      )
    ])
    error_message = "prod's policy must grant neither lambda:UpdateFunctionConfiguration nor sts:AssumeRole"
  }
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : length(regexall("^iam:", action)) == 0
    ])
    error_message = "no Allow statement may grant any iam: action, including DecryptDeployParameters which only renders under prod's inputs (T035 step 3)"
  }
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : length(regexall("\\*", action)) == 0
    ])
    error_message = "no Allow statement may grant any action containing a wildcard — this is the assertion that reddens on kms:* if DecryptDeployParameters is ever widened (T035 step 2, T036 criterion 4)"
  }
  assert {
    condition = alltrue([
      for resource_value in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Resource]) : []
      ]) : resource_value != "*"
    ])
    error_message = "no Allow statement may grant access to Resource = \"*\", including DecryptDeployParameters's own Resource which only renders under prod's inputs (T035)"
  }

  # --- property 3, round 4 (prod side): the same allowlist as dev_fixture's
  # copy above — the SAME var.deploy_action_allowlist, not a second,
  # independently-typed copy — run again here because prod_fixture_control
  # is the ONLY run where DecryptDeployParameters renders at all: this is
  # the run that actually exercises the first residual mutation
  # (Action = ["kms:Decrypt", "kms:ScheduleKeyDeletion"]), which dev_fixture
  # cannot, since kms_key_arn is null there and the statement does not
  # render. Reproduced against this exact fixture: both residual mutations
  # left the suite at 4 passed / 0 failed before this assertion existed.
  assert {
    condition = alltrue([
      for action in flatten([
        for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Effect == "Allow" ? flatten([s.Action]) : []
      ]) : contains(var.deploy_action_allowlist, action)
    ])
    error_message = "every Allow action must be a member of the ten-action allowlist (T035's capabilities), including DecryptDeployParameters's own action, which only renders under prod's inputs and is the statement WP08's residual mutation (kms:Decrypt + kms:ScheduleKeyDeletion) targeted"
  }

  # --- both optional policy statements present when their ARN is set ---
  assert {
    condition     = contains([for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Sid], "DecryptDeployParameters")
    error_message = "a kms:Decrypt statement must exist when kms_key_arn is set"
  }
  assert {
    condition     = contains([for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s.Sid], "DenyStateBucket")
    error_message = "a state-bucket Deny statement must exist when state_bucket_arn is set"
  }
  assert {
    condition     = [for s in jsondecode(aws_iam_role_policy.deploy.policy).Statement : s if s.Sid == "DenyStateBucket"][0].Effect == "Deny"
    error_message = "the state-bucket statement must be an explicit Deny, not an Allow"
  }
}
