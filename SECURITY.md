# Security

wheelhouse-go is in development and has no released version, so don't run it in production.

## Reporting a vulnerability

Report it privately through [GitHub security advisories](https://github.com/iz-ahmad/wheelhouse-go/security/advisories/new). Don't open a public issue. You'll get a reply, and a published advisory once a fix is out.

## Secure defaults and their tests

Every secure default is listed here with the test that proves it.

| Default | Test |
| --- | --- |
| Nobody opens the panel until `Config.CanAccess` says who may | `TestAPanelWithoutCanAccessIsClosedToEveryone` |
| A guest is refused, on pages and on the API | `TestAGuestIsAskedToSignIn` |
| A panel closed to everyone has no sign-in page | `TestAClosedPanelHasNoSignInPage` |
| `wheelhouse:make-user` never takes a password as an option, and never prints one or its hash | `TestAPasswordIsNeverAnOption`, `TestMakingAUserWhoCanSignIn` |
| `wheelhouse:make-user` changes an existing account only when asked to, and never its password | `TestAnExistingUserIsLetIn` |
| `wheelhouse:doctor` never prints the database's password | `TestTheDoctorNeverPrintsTheDatabasePassword` |
| Signing in through the panel asks for the application's two-factor code | `TestAUserWithTwoFactorIsAskedForTheCode`, `TestTheCodeLeadsBackToThePanel`, `TestWithoutAChallengePageTwoFactorNeverSignsIn` |
| A search engine's results never show or count a record outside the policy's scope | `TestCandidatesNeverLeaveTheScope`, `FuzzListParameters` |
| A search engine matches only the `Searchable` columns | `TestTheEngineIsAskedForShownColumnsOnly` |
| The command palette finds no record outside a policy's scope, and searches no resource the user may not open | `TestThePaletteStaysInsideEveryScope`, `TestARefusedResourceIsntSearchedOrNamed` |
| The command palette's searches are limited for each user, and each ends within one time limit for all resources | `TestAPaletteSearchIsLimited`, `TestASlowResourceIsLeftOut`, `TestThePaletteAnswersInTimeHoweverManyResourcesAreSlow` |
| The command palette never shows a secret column | `TestSecretsNeverReachThePalette` |
| A search service's error is never shown to the user | `TestAnEngineErrorIsNeverShown`, `TestTheDoctorLooksAtTheSearchService` |
| Nobody the panel would refuse is signed in by its page | `TestSigningInWithoutAccessIsRefused`, `TestAnAbilityThatFailsNeverSignsIn` |
| A wrong password and an unknown login get the same answer | `TestAWrongPasswordAndAnUnknownLoginLookTheSame` |
| Nobody takes a list away as a file unless its policy's `Export` allows it, with `ViewAny` | `TestExportIsItsOwnAbility`, `TestAnExportNeedsItsAbility` |
| An export never holds a record outside the policy's scope, or a related one outside its own | `TestAnExportNeverLeavesTheScope`, `FuzzListParameters` |
| An export never holds a secret column | `TestAnExportNeverHoldsASecret` |
| Nothing in an exported file runs as a formula | `TestCSVTextIsNeverAFormula`, `TestCSVTextIsNeverAFormulaAfterAnotherSeparator`, `TestExcelTextIsNeverAFormula`, `FuzzSheet` |
| An export is asked by POST with the panel's CSRF token, and holds at most `Exports.Direct` records | `TestAnExportIsRefusedLikeEverythingElse`, `TestAnExportOverTheLimitIsRefused`, `TestDirectIsChecked` |
| A queued export and its file are their owner's alone: to anyone else they don't exist | `TestAnotherUsersExportDoesNotExist`, `TestExportsArePersonal` |
| A person's rights are asked again when a queued export is written, and again when it is downloaded | `TestAQueuedExportAsksAgain`, `TestADownloadAsksAgain`, `TestAQueuedExportRefusesAUserInTheTrash` |
| A queued export never holds more than was asked for when a filter or tab no longer applies | `TestAQueuedExportNeverHoldsMoreThanWasAskedFor` |
| A queued export is refused when the policy's `Scope` or the tab makes another query in the job than in the request | `TestAQueuedExportNeverHoldsMoreThanTheRequestSaw` |
| Exported files are never kept on a public disk | `TestAPublicDiskIsRefused` |
| A failed export never says why to the person who asked | `TestAFailedExportHidesWhy` |
| Exported files, and what a stopped worker left of one, are removed when they expire | `TestExpiredExportsAreCleared`, `TestNothingAWorkerLeftOutlivesItsExport`, `TestClearingIsScheduledOnlyWithAQueue` |
| One person can start 10 exports a minute and 100 a day | `TestExportsAreLimited` |
| One person's searches of lists, pickers and filters, and live checks of a form, are limited to 240 a minute | `TestSearchingIsLimited`, `TestALiveCheckIsNoChange` |
| One person's changes are limited to 300 a minute | `TestChangesAreLimited` |
| A cache that can't count refuses exports and the palette's search, and lets lists and changes go on | `TestABrokenCacheStopsExportsAndNothingElse` |
| Sign-in is limited per login and network, and per network over all logins | `TestGuessingIsLimited`, `TestOnePasswordOnManyAccountsIsLimited`, `TestARefusalForNoAccessCounts` |
| The cache never holds a typed login | `TestTheCacheNeverHoldsTheLogin` |
| Signing in starts a new session with a new CSRF token | `TestTheSessionChangesOnSigningIn` |
| A login with a control character or broken text is refused like any wrong one | `TestBrokenTextIsAnOrdinaryRefusal` |
| Signing in and out are refused from another site | `TestSigningInNeedsTheSameSite`, `TestSigningOutNeedsAPostFromThisSite` |
| After signing in, only a page of the panel is returned to | `TestAGuestSignsInAndReturnsToThePage`, `TestTheApplicationsIntendedPageIsLeftAlone` |
| The application's own login page is used when it has one, so its checks aren't skipped | `TestTheApplicationsLoginPageComesFirst` |
| Signing out ends the browser's session and every "Keep me signed in" | `TestSigningOut` |
| Pressing Back after signing out shows no record | `ui/e2e/sign-in.spec.ts`, "signing out from the menu leaves nothing behind Back" |
| An ability that fails is a server error, never access | `TestAnAbilityThatFailsIsAServerError` |
| A policy's scope or a tab's query that picks a database with `On` is refused, so a record of one database is never saved in another | `TestAScopeOrTabCantPickADatabase`, `TestNothingIsWrittenWhereAScopePicksADatabase`, `TestTheFrameworkKeepsABuildersConnection` |
| Every page and API response the panel answers has a strict Content Security Policy with its own nonce, and can't be framed (requests the framework rejects first, such as a failed CSRF check, carry the framework's headers) | `TestCanAccessDecidesWhoOpensThePanel`, `TestEveryResponseHasItsOwnNonce` |
| Panel pages and API responses are never cached (`no-store`) | `TestCanAccessDecidesWhoOpensThePanel` |
| A record's related records are listed, created and saved only through a parent the user may view, inside both resources' scopes | `TestATableListsOnlyTheParentsRecords`, `TestAViaThatCantBeReadGivesNothing`, `TestUpdatingThroughARelationKeepsTheParent`, `FuzzVia` |
| A `?via=` that can't be applied is refused, never ignored | `TestAViaThatCantBeReadGivesNothing`, `TestViaIsRefusedWhereItIsntRead` |
| The key that ties a record to its parent comes from the parent, never from the request | `TestCreatingThroughARelationSetsTheParent` |
| Attaching, detaching, changing a join row and making a record that gets linked need the parent's `Update`, checked again on the locked parent | `TestLinkingNeedsUpdateOnTheParent`, `TestNewUnderAManyToManyCreatesAndLinks` |
| Only records inside the related resource's scope, and not in the trash, can be attached, detached or have their join row changed | `TestAttachingLinksOnlyWhatTheUserSees`, `TestATrashedRecordCantBeAttached`, `TestDetachingTouchesOnlyWhatTheUserSees`, `TestJoinRowValuesAreChecked` |
| A join row gets only what its form declares, and never a key | `TestJoinRowValuesAreChecked`, `TestEveryMistakeInAJoinRowsFormSaysHowToFixIt` |
| A relationship with a `scope=` links only what it then lists, and repeats no join row | `TestAttachingThroughAScopeKeepsToIt`, `TestAScopedAttachRepeatsNoJoinRow` |
| A column of related records names and counts only what the related resource's policy shows | `TestAToOneColumnShowsTheRelatedValue`, `TestAToManyColumnNamesAFewAndCounts` |
| A `morph_to` field offers and takes only records of a type the user may view, inside its resource's scope and outside the trash | `TestAMorphFieldOffersWhatTheUserMayView`, `TestAMorphFieldTakesARecordTheUserMaySee`, `TestAMorphColumnNamesItsTargetWithOneQueryAType` |
| Writes from another site are refused (CSRF) | `TestAWriteFromAnotherSiteIsRefused`, `TestWritesNeedTheSameSite` |
| The panel closes if its middleware was removed or CSRF excludes it | `TestAPanelWithoutItsMiddlewareServesNothing`, `TestExcludingThePanelFromCSRFStopsItsWrites` |
| Source maps are never served | `TestNothingElseIsServed` |
| The panel closes if the web group signs in another user type by session | `TestAPanelCantShareTheSessionWithAnotherUserType` |
| A session that ends takes the records off the screen | `ui/e2e/list.spec.ts`, "a session that ends while listing replaces the page" |
| A script injected into the page doesn't run | `ui/e2e/gate.spec.ts`, "the policy keeps an injected script from running" |
| A resource with no policy stops startup, unless `Config.AllowAll` opens it to everyone who may open the panel | `TestAResourceNeedsAPolicy` |
| A policy that doesn't say which records are visible stops startup | `TestAResourceNeedsAPolicy` |
| A policy without `ViewAny` refuses everyone | `TestAPolicyAsksTheApplicationsAbilities` |
| Viewing, creating, updating and deleting a record are each refused without their own ability, and a failing one is an error | `TestARecordsAbilities`, `TestCreatingIsItsOwnAbility`, `TestAllowAllAllowsEveryOperation` |
| A form never writes a key, a timestamp or a column named like a secret | `TestEveryMistakeInAFormSaysHowToFixIt`, `TestADerivedFormNeverOffersASecret` |
| A record picker needs the related model's resource, so its policy decides what is offered | `TestEveryMistakeInAFormSaysHowToFixIt`, `TestAForeignKeyWithoutAResourceIsLeftOut` |
| A column named like a secret, or encrypted, is never on a screen, derived or written | `TestEveryCommonSecretNameIsSecret`, `TestDerivedScreensNeverNameASecretColumn`, `TestEveryMistakeInAResourceSaysHowToFixIt` |
| A model whose key is named like a secret stops startup | `TestASecretKeyStopsStartup` |
| A method of a resource that Go would never call stops startup, so a policy can't be lost silently | `TestAMethodGoNeverCallsStopsStartup` |
| A relationship can't read a resource's table through another struct, around its policy | `TestARelationshipToAnotherStructOfAResourcesTableStopsStartup` |
| An action doesn't start the application unless it says who may run it, where the resource has a policy | `TestEveryMistakeInAnActionSaysHowToFixIt` |
| An action runs only on a record within the scope that the user may view and may run it on, asked again on the locked record, and before its inputs are read; a failing ability is an error | `TestAnActionOutsideTheScopeIsNotFound`, `TestAnActionNeedsViewAndCan`, `TestAnActionThatNoLongerApplies`, `TestAnAbilityThatFailsIsAnErrorNotAccess`, `TestTwoRunsAtOnceDoItOnce`, `TestAnActionRunsOnALockedRecord`, `TestSomeoneRefusedLearnsNothingFromTheForm` |
| Actions run only by POST with CSRF on, and only for those who may open the list | `TestAnActionNeedsPostAndCSRF`, `TestActionsNeedTheList`, `TestActionsAreRefusedLikeEverythingElse` |
| A selection never leaves the scope, and a record that left it isn't named | `TestASelectionNeverLeavesTheScope`, `FuzzSelection` |
| A run over all that match never exceeds what was confirmed, and one request takes at most 100 records | `TestAChangedCountAsksAgain`, `TestARunNeverExceedsWhatWasConfirmed`, `TestMatchingIsRefusedWhenItCannotBeTold`, `TestTheSelectionsShapeIsChecked` |
| An action's result leads only to a page of the panel or a path on this site | `TestResultsOnlyLeadToThisSite` |
| An action's error is never shown unless it was written for the person, and its record is left as it was | `TestAnUnexpectedErrorIsReportedAndNotShown`, `TestAnUnexpectedErrorStopsTheRun`, `TestOneFailureUndoesOneRecord` |
| An action's picker offers and takes only what the related policy allows | `TestAPickedRecordMustBeVisible` |
| Listing records runs no action's ability for each row | `TestTheListRunsNoAbilityForEachRow` |
| A queued run and its report are their owner's alone, and a run is asked, stopped and removed only from this site | `TestRunsArePersonal`, `TestAnotherUsersRunDoesNotExist`, `TestRunsNeedThisSite`, `TestQueueingAsksTheResource` |
| A person's rights are asked again while a queued run works, and its report names records only to those who may still open the list | `TestARunAsksAgain`, `TestRefusalsGoWithTheRight` |
| A queued run stays within what was asked: never more records than were counted, none made since, nothing thrown away since for a restore or a delete for good, and it stops when the policy's `Scope`, a filter or the tab makes another query than was asked for. It keeps the question, not the records, so an older one that comes to match may take the place of one that was counted | `TestARunNeverTakesMoreThanWasConfirmed`, `TestARecordMadeWhileARunWaitsIsLeftAlone`, `TestARecordMadeLaterWithALowerKeyIsLeftOut`, `TestARunIsRefusedWhenItsQueryDiffers`, `TestARunStopsWhenItsListChangesHalfway`, `TestARunLeavesWhatWasTrashedAfterItWasAskedFor`, `TestQueueingCountsAgain` |
| What a queued run's form asked is erased when the run ends | `TestEndingARunErasesItsInput` |
| One person has at most three queued runs unfinished | `TestThreeUnfinishedRuns`, `TestAPersonHasAFewRunsAtATime` |
| A queued run that fails never says why to the person who asked | `TestAFailedRunHidesWhy` |
| A record in the trash is nowhere else: no list, count, total, search, picker, action, edit or address shows it, whatever the policy's `Scope` adds. Only its name still shows where another record points at it | `TestATrashedRecordIsNowhere`, `TestATrashedRecordCantBeChanged`, `TestAScopeCantBringATrashedRecordBack`, `TestAnEngineCantBringATrashedRecordBack` |
| Moving to the trash, restoring and deleting for good each need their own ability, stay within the policy's scope, and are refused from another site | `TestEachOfTheThreeNeedsItsOwnAbility`, `TestTheTrashStaysWithinTheScope`, `TestTheTrashIsRefusedLikeEverythingElse` |
| Only a record in the trash can be deleted for good, and a restore never leaves a record where its sender can't see it | `TestOnlyWhatIsInTheTrashCanBeRestoredOrDeletedForGood`, `TestARecordCantBeRestoredOutOfSight` |
| The user provider of the sign-in guide keeps a user in the trash out, signed in or not | `TestTheGuidesProvidersKeepThemOut` |
| An edit of one value is checked like a save: the same `Update` ability, scope, rules and hooks, and only a field the form shows for that record and can write | `TestAnEditNeedsUpdate`, `TestAnEditOutsideTheScopeIsNotFound`, `TestAnEditThatLeavesTheScopeIsUndone`, `TestAnEditOfAnUnknownReadOnlyOrHiddenField`, `TestAnEditRunsTheFormsRules`, `TestAnEditIsRefusedLikeEverythingElse` |
| An edit of one value never overwrites one its sender didn't see | `TestAnEditOfAStaleFieldIsRefused`, `TestAChangeWhileAnEditIsSavedIsNotLost`, `TestTwoEditsAtOnceKeepOne` |
| The answer to an edit, and its refusal, hold no secret | `TestAnEditAnswersWithNoSecret` |
| Records are read through one query that applies the policy's scope, and no scope means no query | `TestCountingStaysInTheScope`, `TestNoScopeMeansNoRecords`, `TestOnlyThisPackageStartsAQuery` |
| Records, counts and searches hold only what the policy's scope does | `TestRecordsOutsideTheScopeDontExist`, `TestSearchStaysInsideTheScope` |
| Search, filters, tabs and lookups by key apply to every query of a `Scope` that uses `Union` | `TestEveryConditionAppliesToAScopeWithAUnion` |
| A tab, and a filter, narrow what the policy's scope allows and can't widen it | `TestATabStaysInsideTheScope`, `TestATabWithAUnionStaysInsideTheScope`, `TestTabCountsStayInTheScope`, `FuzzListParameters` |
| Only a list's own filters are applied, to their own columns, with bound values of the column's type, and never to a secret | `TestWhatAFilterReads`, `TestUnknownFiltersAreLeftOut`, `TestEveryMistakeInAFilterSaysHowToFixIt` |
| A relationship filter offers and matches only records its own policy shows, so it can't reveal what points at a hidden one | `TestAFilterNeverReachesAHiddenRecord`, `TestFilterOptionsFollowTheRelatedPolicy` |
| A resource the user may not open gives no tab counts and no filter options | `TestARefusedResourceHasNoFiltersOrCounts` |
| A cached count or total is shared only between requests whose query, values and database connection are the same, and a write through the panel starts it afresh | `TestTwoScopesNeverShareACount`, `TestValuesOfDifferentTypesNeverShareACount`, `TestTwoDatabasesNeverShareACount`, `TestAWriteStartsTheCountAfresh` |
| A cursor is encrypted and signed with `APP_KEY`, so only one the panel wrote is read and no value in it comes from a request. It never leads outside the policy's scope, and one that can't be read gives the first page, never an error | `TestOnlyACursorThePanelWroteIsRead`, `TestACursorNeverLeavesTheScope`, `TestABrokenCursorStartsOver`, `TestACursorWithAZeroByteStartsOver`, `FuzzCursor` |
| Counting what a run over all that match would act on is refused like the list, stays within the scope and goes no further than 10,000 | `TestMatchingSaysHowManyTheListHolds`, `TestACappedCountStopsAtTenThousand`, `TestSelectingOverTenThousandIsRefused` |
| A list request carries at most 100 filter values of 200 characters | `TestTooManyFiltersAreRefused` |
| An advanced filter, however its groups are nested, narrows what the policy's scope allows and never widens it | `TestAnExpressionStaysInsideTheScope`, `FuzzWhere`, `FuzzListParameters` |
| A column masked with `Display` gets no filter unless the application names one | `TestNoFilterIsDerivedFromAMaskedColumn`, `TestFieldsLeaveOutWhatIsHidden` |
| An advanced filter's conditions use no secret or masked column, and never tell what a hidden record holds or what points at one | `TestFieldsLeaveOutWhatIsHidden`, `TestConditionsNeverTellWhatIsHidden` |
| An advanced filter that can't be read whole is refused, never applied in part, so nothing outside it is listed, exported or deleted | `TestAnExpressionThatCantBeReadIsRefusedEverywhere`, `TestWhatAnExpressionRefuses`, `TestConditionsNeverTellWhatIsHidden`, `TestAQueuedExportStopsWhenItsExpressionNoLongerReads`, `TestARunStopsWhenItsExpressionNoLongerReads`, `TestAnExpressionsRelatedRecordsAreInItsShape` |
| An advanced filter holds 20 conditions, 3 levels of groups, 50 values and 2,000 characters, and a request with one is limited as a search is | `TestAnExpressionThatCantBeReadIsRefusedEverywhere`, `TestAnExpressionCountsAsASearch` |
| Saved views and column choices are their owner's: nobody else reads, changes or deletes them | `TestViewsArePersonal`, `TestColumnChoicesAreKept`, `TestUserIDsThatDifferInCaseAreTwoPeople` |
| A resource the user may not open gives and takes no views or column choices, and another site can't change them | `TestARefusedResourceHasNoViews`, `TestAnotherSiteCantChangeViews` |
| A view's name and address are limited, and a person keeps at most 50 views on a resource | `TestAViewIsChecked` |
| Opening a saved view can't leave the list it belongs to | `ui/src/list/listState.test.ts`, "cannot lead off the list" |
| A resource the user may not open is absent from the menu and refused by the API | `TestARefusedResourceIsAbsentAndClosed` |
| A related record's name follows its own resource's policy | `TestARelatedNameFollowsItsOwnPolicy` |
| Secret columns are never read for a list or sent | `TestSecretsAreNeverSelected`, `TestARelatedModelsSecretsStayInTheDatabase`, `TestNoResponseHoldsASecret` |
| Search is literal, cleaned and limited, and the sort and page size come from a list | `TestSearchIsLiteralAndIgnoresCase`, `TestSearchSurvivesBrokenText`, `TestALongSearchIsRefused`, `TestAnUnknownSortUsesTheDefault`, `TestAnOldLinkStillOpens` |
| The preferences cookie is encrypted and `HttpOnly`, only known values are read, and another site can't change it | `TestPreferences`, `TestACookieThatIsNotOursMeansTheDefaults`, `TestAnotherSiteCantChangePreferences` |
| Brand images are paths on this site, and the accent is a color | `TestImagesMustBeOnThisSite`, `TestABadAccentStopsStartup` |
| Reading, saving and deleting a record start from the policy's scope, and a record outside it answers 404 | `TestARecordOutsideTheScopeIs404Everywhere` |
| A save can't move a record out of what the user may see | `TestARecordCantLeaveTheScope`, `TestASaveThatWouldHideTheRecordIsRolledBack` |
| An amount is checked against its currency and its column, however a stored currency is written | `TestMoneyIsCheckedInAnyStoredCurrency` |
| Only the form's fields are written; keys, timestamps and read-only fields sent anyway are ignored | `TestOnlyFormFieldsAreWritten` |
| Editing a record needs `View` as well as `Update` | `TestEachOperationAsksItsOwnAbility` |
| A save of a record changed since it was read is refused | `TestAStaleWriteIsRefused`, `TestOfEightWritersOneWins` |
| What the database refuses is answered in the panel's words, never its own | `TestWhatTheDatabaseRefusesIsSaidInWords` |
| A total counts only what the list would show: the policy's scope, then the tab, filters and search | `TestTotalsNeverLeaveTheScope`, `TestTotalsAreRefusedLikeTheList`, `FuzzListParameters` |
| A record picker offers and takes only what the related policy allows, and a hidden link isn't named | `TestOptionsOfferWhatTheUserMaySee`, `TestOptionsOfAResourceTheUserMayNotSeeAreRefused`, `TestAnInvisibleLinkIsKeptAndNotNamed` |
| A many-to-many picker takes at most 100 records the related policy shows, checked again as they are linked, and a save detaches only those | `TestAPickerRefusesWhatCantBePicked`, `TestARecordHiddenSinceItWasCheckedIsNotAttached`, `TestASavedPickerKeepsTheHiddenLinks`, `TestTooManyLinksAreReadOnly` |
| A live check writes and locks nothing | `TestALiveCheckWritesAndLocksNothing` |
| No record, form, conflict or validation response holds a secret | `TestNoRecordResponseHoldsASecret` |
| A draft is offered only to the user who typed it, on the same panel, resource and record | `ui/e2e/drafts.spec.ts`, "another user isn’t offered it"; `ui/src/form/draft.test.ts` |
| A resource with `NoDrafts` keeps nothing in the browser | `ui/e2e/drafts.spec.ts`, "a resource without drafts stores nothing" |
| A session that ends while editing covers the form | `ui/e2e/record.spec.ts`, "another user signing in doesn’t see the form" |
| A tab left open reloads when someone else has signed in since | `ui/e2e/inflight.spec.ts`, "another user signing in replaces the page on focus", "a user who may not open the panel replaces the page too" |
| After installing, nobody is an admin, and the `IsAdmin` flag the installer adds is in no screen or response | `TestInstalling`, `TestTheFlagThatLetsUsersInIsInNoResponse` |
| A detail page shows no secret, no record outside the policy's scope, and nothing of a related record the user may not see | `TestADetailNeverShowsASecret`, `TestADetailOfARecordOutsideTheScope`, `TestADetailHidesARelatedRecordTheUserMayNotSee`, `TestNoRecordResponseHoldsASecret` |
| A flag the user model already had is kept, and the installer says who it lets in | `TestReusingAFlagIsSaid` |
| A policy written by `wheelhouse:make-resource` refuses everyone | `TestAResourceWithoutAllowAllGetsAPolicy` |
| Writing out a trimmed resource brings back no column | `TestATrimmedResourceStaysTrimmed` |
| The installer never prints a value of `.env` | `TestTheInstallerNeverPrintsEnvValues` |

## What the application has to keep true

The command palette, like a list, shows a record without asking `View` about it. Keep a record from someone with `Scope`.

Secrets are recognized only by their column and field names, and by `crypt.Encrypted`. Tag a secret with an unusual name `json:"-"`, and don't name it in `Table` or `Only`.

A queued export runs outside a request. One whose `Scope` or tab makes another query there is refused, but a `Display` function, or a `Scope` that reads a value without putting it in the query, isn't checked: see [what a job can't see](docs/exports.md#what-a-job-cant-see).

Where `Config.Exports.Disk` is a bucket, keep it private. The panel refuses the `public` disk and a local disk marked public, but can't see how a bucket is set.

The limits on signing in, and on each person's exports, searches and changes, are counted in the application's cache. With more than one process, set `CACHE_STORE` to a shared store: `memory` counts in each process apart, and `discard` counts nothing. Behind a load balancer, list it in `Middleware.TrustedProxies`, or every visitor shares one network's count, and one person's guessing locks everyone out.

With `SESSION_DRIVER=cookie`, the framework's default when none is set, the session lives in the browser's cookie. Signing out clears it there, but can't recall a copy made earlier, which works until the session lapses or the password changes. Use the `database` or `redis` driver where that matters.

Serve the panel over HTTPS. Passwords and session cookies cross the network, and sign-in's protection against forged requests relies on a header browsers send only to secure origins.

The panel's sign-in page asks for a password, and for the framework's two-factor code. If your own login asks for more, name its route `login` and leave `Config.OwnSignIn` off.

Drafts of unsaved forms stay in the browser's `localStorage`, unencrypted, until the record is saved or a week has passed, and signing out doesn't remove them. Set `Meta.NoDrafts` where a form holds what shouldn't stay on a device, such as on shared computers.

The panel signs in users of the type given to `wheelhouse.New`. Don't sign in a second user type by session anywhere in the application, a route group included: the session holds only an ID, so that type's user would open the panel as whoever has the same ID.
