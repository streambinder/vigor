// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for English (`en`).
class AppLocalizationsEn extends AppLocalizations {
  AppLocalizationsEn([String locale = 'en']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Home';

  @override
  String get navActivity => 'Activity';

  @override
  String get navProfile => 'Profile';

  @override
  String get storageErrorTitle => 'Vigor - Storage Error';

  @override
  String get storageUnavailable => 'Storage Unavailable';

  @override
  String get storageErrorMessage =>
      'Secure storage required. Check browser settings.';

  @override
  String get signInWithGoogle => 'Sign in with Google';

  @override
  String get signingIn => 'Signing in...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Failed to initialize Google Sign In';

  @override
  String signInError(String message) {
    return 'Sign-in error: $message';
  }

  @override
  String get googleSignInFailed => 'Google sign-in failed';

  @override
  String get failedToGetAuthToken => 'Failed to get authentication token';

  @override
  String errorProcessingSignIn(String message) {
    return 'Error processing sign-in: $message';
  }

  @override
  String get googleSignInInitializing =>
      'Google Sign In is still initializing...';

  @override
  String get readyToTrain => 'Ready to train?';

  @override
  String get generateTrainingDescription =>
      'Create a workout tailored to your goals';

  @override
  String get generateTraining => 'Generate Training';

  @override
  String get refresh => 'Refresh';

  @override
  String get logout => 'Logout';

  @override
  String get userDataRefreshed => 'User data refreshed';

  @override
  String get editProfile => 'Edit Profile';

  @override
  String get settings => 'Settings';

  @override
  String get other => 'Other';

  @override
  String get deleteGym => 'Delete Gym';

  @override
  String deleteGymConfirmation(String name) {
    return 'Delete \"$name\"?';
  }

  @override
  String get cancel => 'Cancel';

  @override
  String get delete => 'Delete';

  @override
  String get logoutConfirmation => 'Logout?';

  @override
  String get deleteAccount => 'Delete Account';

  @override
  String get deleteAccountConfirmation =>
      'Delete your account? This cannot be undone.';

  @override
  String get accountDeletedSuccessfully => 'Account deleted successfully';

  @override
  String get failedToDeleteAccount => 'Failed to delete account';

  @override
  String get failedToLoadGyms => 'Failed to load gyms';

  @override
  String get gymAddedSuccessfully => 'Gym added successfully';

  @override
  String get failedToAddGym => 'Failed to add gym';

  @override
  String get gymUpdatedSuccessfully => 'Gym updated successfully';

  @override
  String get failedToUpdateGym => 'Failed to update gym';

  @override
  String get gymDeletedSuccessfully => 'Gym deleted successfully';

  @override
  String get failedToDeleteGym => 'Failed to delete gym';

  @override
  String get birthdate => 'Birthdate';

  @override
  String get gender => 'Gender';

  @override
  String get language => 'Language';

  @override
  String get height => 'Height';

  @override
  String get weight => 'Weight';

  @override
  String get heightUnit => 'cm';

  @override
  String get weightUnit => 'kg';

  @override
  String heightWithUnit(double value) {
    return '$value cm';
  }

  @override
  String weightWithUnit(double value) {
    return '$value kg';
  }

  @override
  String get goals => 'Goals';

  @override
  String get injuries => 'Injuries';

  @override
  String get limitations => 'Limitations';

  @override
  String get conditions => 'Conditions';

  @override
  String get favorites => 'Favorites';

  @override
  String get personalDetails => 'Personal Details';

  @override
  String get healthAndGoals => 'Health & Goals';

  @override
  String get exercises => 'Exercises';

  @override
  String get equipment => 'Equipment';

  @override
  String startedDate(String date) {
    return 'Started: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Year: $year';
  }

  @override
  String get myGyms => 'Gyms';

  @override
  String get addGym => 'Add Gym';

  @override
  String get noGymsAddedYet => 'No gyms added yet';

  @override
  String get addYourFirstGym => 'Add Your First Gym';

  @override
  String get removeDefault => 'Remove Default';

  @override
  String get setAsDefault => 'Set as Default';

  @override
  String get edit => 'Edit';

  @override
  String get quickActions => 'Quick Actions';

  @override
  String get dangerZone => 'Danger Zone';

  @override
  String get completeYourProfile => 'Complete Your Profile';

  @override
  String get updateYourProfileInfo => 'Update your info below.';

  @override
  String get pleaseCompleteProfile => 'Complete your profile. * = required.';

  @override
  String get firstName => 'First Name';

  @override
  String get lastName => 'Last Name';

  @override
  String get birthDate => 'Birth Date';

  @override
  String get male => 'Male';

  @override
  String get female => 'Female';

  @override
  String get selectLanguage => 'Select language';

  @override
  String get heightCm => 'Height (cm)';

  @override
  String get weightKg => 'Weight (kg)';

  @override
  String get required => 'Required';

  @override
  String get invalid => 'Invalid';

  @override
  String get pleaseSelectBirthDate => 'Please select your birth date';

  @override
  String get pleaseAddAtLeastOneGoal => 'Please add at least one goal';

  @override
  String get pleaseSelectLanguage => 'Please select your language';

  @override
  String get addAGoal => 'Add a goal';

  @override
  String get injuryDescription => 'Injury description';

  @override
  String get year => 'Year';

  @override
  String get addALimitation => 'Add a limitation';

  @override
  String get addACondition => 'Add a condition';

  @override
  String get favoriteExercisesHint => 'e.g., squats, pull-ups, running';

  @override
  String get favoriteEquipmentHint => 'e.g., dumbbells, barbell, kettlebell';

  @override
  String get saveChanges => 'Save Changes';

  @override
  String get saveProfile => 'Save Profile';

  @override
  String get optionalLeaveEmpty => '(Optional)';

  @override
  String get optionalExercisesPrefer => '(Optional)';

  @override
  String get optionalEquipmentPrefer => '(Optional)';

  @override
  String get optionalWorkoutTypesPrefer => '(Optional)';

  @override
  String get favoriteExercises => 'Favorite Exercises';

  @override
  String get favoriteEquipment => 'Favorite Equipment';

  @override
  String get favoriteWorkoutTypes => 'Preferred Workout Types';

  @override
  String get workoutTypeStrength => 'Strength';

  @override
  String get workoutTypeStrengthDescription =>
      'Build maximal force with heavy loads and full rest';

  @override
  String get workoutTypeSupersets => 'Supersets';

  @override
  String get workoutTypeSupersetsDescription =>
      'Pair opposing muscles back-to-back for time-efficient training';

  @override
  String get workoutTypeCircuit => 'Circuit';

  @override
  String get workoutTypeCircuitDescription =>
      'Move through stations with minimal rest for conditioning';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Every Minute On the Minute: complete reps then rest until next minute';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'As Many Rounds As Possible within a time cap';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Alternate high-intensity bursts with short recovery';

  @override
  String get workoutTypeForTime => 'For Time';

  @override
  String get workoutTypeForTimeDescription =>
      'Complete the workout as fast as possible';

  @override
  String get workoutTypeEndurance => 'Endurance';

  @override
  String get workoutTypeEnduranceDescription =>
      'Sustained effort at moderate intensity for aerobic capacity';

  @override
  String get workoutTypeMobility => 'Mobility';

  @override
  String get workoutTypeMobilityDescription =>
      'Improve range of motion and joint health';

  @override
  String get methodologyOptional => 'Methodology (optional)';

  @override
  String get trainingTypeOptional => 'Training type (optional)';

  @override
  String get trainingTypeAuto => 'Auto';

  @override
  String get trainingTypeFreeWeights => 'Free weights';

  @override
  String get trainingTypeMachinesCables => 'Machines and cables';

  @override
  String get trainingTypeBodyweight => 'Bodyweight';

  @override
  String get trainingTypeBands => 'Resistance bands';

  @override
  String get trainingTypeSpecial => 'Other / Special';

  @override
  String get methodologyAuto => 'Auto';

  @override
  String get goalsOptional => 'Goals (optional)';

  @override
  String get musclesOptional => 'Muscles (optional)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Advanced';

  @override
  String get failedToUpdateProfile => 'Failed to update profile';

  @override
  String get activity => 'Activity';

  @override
  String get noTrainingsYet => 'No trainings yet';

  @override
  String get generateFirstTraining => 'Create your first training from Home';

  @override
  String get noTrainingAvailable => 'No training yet. Generate one.';

  @override
  String get availableTrainings => 'Available trainings';

  @override
  String get pastTrainings => 'Past trainings';

  @override
  String get stale => 'Stale';

  @override
  String get today => 'Today';

  @override
  String get yesterday => 'Yesterday';

  @override
  String daysAgo(int count) {
    return '${count}d ago';
  }

  @override
  String get available => 'Available';

  @override
  String get completed => 'Completed';

  @override
  String get completedSingular => 'Complete';

  @override
  String get noPastTrainings => 'No completed trainings yet';

  @override
  String get copied => 'Copied';

  @override
  String durationMin(int minutes) {
    return '$minutes min';
  }

  @override
  String durationHr(int hours) {
    return '$hours hr';
  }

  @override
  String durationHrMin(int hours, int minutes) {
    return '$hours hr $minutes min';
  }

  @override
  String get failedToLoadTrainings => 'Failed to load trainings';

  @override
  String get startTraining => 'Start Training';

  @override
  String get cloneTraining => 'Clone Training';

  @override
  String get addPartner => 'Add Partner';

  @override
  String get shareWithUser => 'Share with User';

  @override
  String get deleteTraining => 'Delete Training';

  @override
  String get leaveTraining => 'Leave Training';

  @override
  String get reportIssue => 'Report issue';

  @override
  String deleteTrainingConfirmation(String name) {
    return 'Delete \"$name\"? This cannot be undone.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return 'Leave \"$name\"? You won\'t see it anymore.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return 'Add $userName as a partner to \"$trainingName\"?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return 'Clone \"$name\" to your trainings?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return 'Share \"$trainingName\" with $userName?';
  }

  @override
  String get trainingDeletedSuccessfully => 'Training deleted successfully';

  @override
  String get failedToDeleteTraining => 'Failed to delete training';

  @override
  String get leftTrainingSuccessfully => 'Left training successfully';

  @override
  String get partnerAddedSuccessfully => 'Partner added successfully';

  @override
  String get failedToAddPartner => 'Failed to add partner';

  @override
  String get trainingSharedSuccessfully => 'Training shared successfully';

  @override
  String get failedToShareTraining => 'Failed to share training';

  @override
  String get trainingCloned => 'Training cloned';

  @override
  String get failedToCloneTraining => 'Failed to clone training';

  @override
  String get trainingMarkedAsComplete => 'Training completed';

  @override
  String get failedToCompleteTraining => 'Failed to complete training';

  @override
  String get feedback => 'Feedback';

  @override
  String get feedbackUpdated => 'Feedback updated';

  @override
  String get failedToUpdateFeedback => 'Failed to update feedback';

  @override
  String get reportSubmitted => 'Report submitted';

  @override
  String get failedToSubmitReport => 'Failed to submit report';

  @override
  String get shuffleExercise => 'Shuffle exercise';

  @override
  String get exerciseShuffled => 'Exercise shuffled';

  @override
  String get failedToShuffleExercise => 'Failed to shuffle exercise';

  @override
  String get strategy => 'Strategy';

  @override
  String get typeSelection => 'Type Selection';

  @override
  String get progression => 'Progression';

  @override
  String get constraints => 'Constraints';

  @override
  String get researchApplied => 'Research Applied';

  @override
  String get targetMuscles => 'Target Muscles';

  @override
  String get naming => 'Naming';

  @override
  String get trainingRoutines => 'Training';

  @override
  String get noEquipment => 'No equipment';

  @override
  String blockNumber(int number) {
    return 'Block $number';
  }

  @override
  String repeatsCount(int count) {
    return '${count}x';
  }

  @override
  String durationSeconds(int seconds) {
    return '${seconds}s';
  }

  @override
  String restSeconds(int seconds) {
    return '${seconds}s rest';
  }

  @override
  String repsCount(int count) {
    return '$count reps';
  }

  @override
  String weightKgValue(double value) {
    return '$value kg';
  }

  @override
  String get markAsComplete => 'Mark as Complete';

  @override
  String get updateFeedback => 'Update Feedback';

  @override
  String get references => 'References';

  @override
  String get literature => 'Literature';

  @override
  String get request => 'Request';

  @override
  String get describeIssue => 'Describe the issue...';

  @override
  String get submit => 'Submit';

  @override
  String get close => 'Close';

  @override
  String get add => 'Add';

  @override
  String get update => 'Update';

  @override
  String get clone => 'Clone';

  @override
  String get copySummary => 'Copy Summary';

  @override
  String get summaryCopied => 'Summary copied to clipboard';

  @override
  String get routineWarmup => 'Warmup';

  @override
  String get routineWork => 'Work';

  @override
  String get routineCooldown => 'Cooldown';

  @override
  String get share => 'Share';

  @override
  String get leave => 'Leave';

  @override
  String get tapToStart => 'Tap to start';

  @override
  String get tapWhenDone => 'Tap when done';

  @override
  String get trainingCompleted => 'Training Completed!';

  @override
  String greatJobCompleting(String name) {
    return 'Great job completing $name';
  }

  @override
  String get done => 'Done';

  @override
  String get complete => 'Complete';

  @override
  String routineCounter(int current, int total) {
    return 'Routine $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Block $current/$total';
  }

  @override
  String get exitTraining => 'Exit Training?';

  @override
  String get whatWouldYouLikeToDo => 'What next?';

  @override
  String get exit => 'Exit';

  @override
  String get continueTraining => 'Continue';

  @override
  String get stop => 'Stop';

  @override
  String get stopTraining => 'Stop Training?';

  @override
  String get stopTrainingConfirm => 'Timer progress will be lost.';

  @override
  String get failedToMarkComplete => 'Failed to complete training';

  @override
  String get durationMinutes => 'Duration (minutes)';

  @override
  String get bodyweight => 'Bodyweight';

  @override
  String get gym => 'Gym';

  @override
  String get custom => 'Other';

  @override
  String get noEquipmentBodyweightOnly => 'Bodyweight only';

  @override
  String get noGymsDefinedCreateOne => 'No gyms. Create one in profile.';

  @override
  String get selectAGym => 'Select a gym';

  @override
  String get addEquipment => 'Add Equipment';

  @override
  String get addEquipmentAvailable => 'Add your available equipment';

  @override
  String get includeWarmupCooldown => 'Include warm-up & cooldown';

  @override
  String get equipmentPlaceholder => 'e.g., Barbell, Dumbbells';

  @override
  String get customPromptOptional => 'Custom Prompt (optional)';

  @override
  String get defaultPrompt => 'Default Prompt';

  @override
  String get defaultPromptHint =>
      'Standing guidance added to every generated training, e.g. avoid high-impact jumps';

  @override
  String get useDefaultPrompt => 'Use profile prompt';

  @override
  String get noProfilePromptSet =>
      'No profile prompt set. Add one in your profile to enable this.';

  @override
  String get focusOnUpperBody => 'e.g., Focus on upper body';

  @override
  String get trainingPartnersOptional => 'Partner';

  @override
  String get generatingTraining => 'Generating your training...';

  @override
  String get thisMayTakeAMoment => 'This may take a moment';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Generation failed, retrying #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully =>
      'Training generated successfully!';

  @override
  String get failedToGenerateTraining => 'Failed to generate training';

  @override
  String get generationAlreadyInProgress =>
      'A training is already being generated. Please wait for it to finish.';

  @override
  String get stillGenerating => 'Still generating your training...';

  @override
  String get generate => 'Generate';

  @override
  String get generationStepAnalyzeRecovery => 'Analyzing recovery data...';

  @override
  String get generationStepReviewHistory => 'Reviewing training history...';

  @override
  String get generationStepCheckConstraints => 'Checking constraints...';

  @override
  String get generationStepPickType => 'Choosing training type...';

  @override
  String get generationStepPickStrategy => 'Choosing strategy...';

  @override
  String get generationStepSelectExercises => 'Selecting exercises...';

  @override
  String get generationStepProgramLoad => 'Programming sets & reps...';

  @override
  String get generationStepWriteCopy => 'Writing session details...';

  @override
  String get generationStepStructure => 'Finalizing...';

  @override
  String get generationStepDeriveParams => 'Planning your session...';

  @override
  String get generationStepTargetMuscles => 'Targeting muscles...';

  @override
  String get editGym => 'Edit Gym';

  @override
  String get gymName => 'Gym Name';

  @override
  String get gymNamePlaceholder => 'e.g., Home Gym, LA Fitness';

  @override
  String get availableWeights => 'Available Weights';

  @override
  String get availableWeightsHint =>
      'Configure weight options for weighted modifiers at this gym.';

  @override
  String get noEquipmentAddedYet => 'No equipment added yet';

  @override
  String get pleaseEnterGymName => 'Please enter a gym name';

  @override
  String get addAllEquipment => 'Add All';

  @override
  String get failedToLoadEquipment => 'Failed to load equipment';

  @override
  String get selectUser => 'Select User';

  @override
  String get searchByName => 'Search by name';

  @override
  String get noUsersAvailable => 'No users available';

  @override
  String get noMatchingUsers => 'No matching users';

  @override
  String get noMatchingEquipment => 'No matching equipment';

  @override
  String get instructions => 'Instructions';

  @override
  String get howWasYourTraining => 'How was your training?';

  @override
  String get anyAdditionalComments => 'Any additional comments?';

  @override
  String get actualDuration => 'Actual duration (min)';

  @override
  String get performedValues => 'Performed values';

  @override
  String get notPerformed => 'Not performed';

  @override
  String get repsLabel => 'Reps';

  @override
  String get durationSecondsLabel => 'Duration (s)';

  @override
  String get impossible => 'Can\'t do';

  @override
  String get tooHard => 'Too hard';

  @override
  String get ok => 'OK';

  @override
  String get easy => 'Easy';

  @override
  String get tooEasy => 'Too easy';

  @override
  String get flag => 'Flag';

  @override
  String get profile => 'Profile';

  @override
  String get languageEnglish => 'English';

  @override
  String get languageItaliano => 'Italiano';

  @override
  String get languageEspanol => 'Español';

  @override
  String get languageFrancais => 'Français';

  @override
  String get languageDeutsch => 'Deutsch';

  @override
  String get languagePortugues => 'Português';

  @override
  String get languageRussian => 'Русский';

  @override
  String get languageChinese => '中文';

  @override
  String get languageJapanese => '日本語';

  @override
  String get languageKorean => '한국어';

  @override
  String nextExercise(String name) {
    return 'Next: $name';
  }

  @override
  String get rest => 'Rest';

  @override
  String get upcoming => 'Upcoming';

  @override
  String get yourProgress => 'Your Progress';

  @override
  String trainingsCompleted(int count) {
    return '$count trainings completed';
  }

  @override
  String get completedTrainings => 'completed trainings';

  @override
  String get partneredTrainings => 'partnered trainings';

  @override
  String get muscleActivity => 'Muscle Activity';

  @override
  String get failedToLoadProgress => 'Failed to load progress';

  @override
  String get noProgressYet => 'Complete trainings to see your progress';

  @override
  String get calibration => 'Calibration';

  @override
  String get calibrationAutoOnlyHint =>
      'During calibration, only Auto training generation is available — you can still add a partner, change the duration, or pick your gym and equipment';

  @override
  String get calibrationGlobal => 'Global';

  @override
  String get calibrationNeeded =>
      'Complete your first training for Vigor to calibrate recommendations to your level';

  @override
  String get calibrationDescription =>
      'During calibration, the platform collects data from your feedback to make an initial assessment of your fitness level';

  @override
  String get calibrationInProgress =>
      'Your trainings are getting smarter with each session';

  @override
  String get calibrationTrainingNote =>
      'This training may not fully match your goals — the system is still learning your fitness level and prioritizing movement variety to build a complete profile';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total muscle groups calibrated';
  }

  @override
  String get capabilities => 'Capabilities';

  @override
  String get muscleHeatMap => 'Muscle Heat Map';

  @override
  String get heatResting => 'Resting';

  @override
  String get heatRecovered => 'Recovered';

  @override
  String get heatActive => 'Active';

  @override
  String get heatWarm => 'Warm';

  @override
  String get heatHot => 'Hot';

  @override
  String get noTrainingsCompletedYet => 'Start training to see something here';

  @override
  String get theme => 'Theme';

  @override
  String get themeAuto => 'Auto';

  @override
  String get themeLight => 'Light';

  @override
  String get themeDark => 'Dark';

  @override
  String get themeAutoDescription => 'Follow system settings';

  @override
  String get appearance => 'Appearance';

  @override
  String get trainingDefaults => 'Defaults';

  @override
  String get defaultDuration => 'Training Duration';

  @override
  String get warmupCooldown => 'Warmup and cooldown';

  @override
  String get timer => 'Timer';

  @override
  String get intervalJingle => 'Whistle at interval change';

  @override
  String get duckOtherAudio => 'Lower other audio';

  @override
  String get duckOtherAudioDescription =>
      'Reduce volume of music and other apps during whistle';

  @override
  String get liveTimerNotification => 'Live timer notification';

  @override
  String get liveTimerNotificationDescription =>
      'Show elapsed time and controls in the status bar during training';

  @override
  String get goalHypertrophy => 'Muscle Building';

  @override
  String get goalHypertrophyDescription =>
      'Build muscle size with targeted resistance training';

  @override
  String get goalFatLoss => 'Fat Loss';

  @override
  String get goalFatLossDescription =>
      'Burn calories and reduce body fat with high-energy workouts';

  @override
  String get goalToning => 'Toning';

  @override
  String get goalToningDescription =>
      'Develop lean muscle definition and a fit appearance';

  @override
  String get goalPosture => 'Posture';

  @override
  String get goalPostureDescription =>
      'Strengthen your back and core for better alignment';

  @override
  String get goalRehabilitation => 'Rehabilitation';

  @override
  String get goalRehabilitationDescription =>
      'Safe, controlled exercises for injury recovery';

  @override
  String get goalWellness => 'Wellness';

  @override
  String get goalWellnessDescription =>
      'Balanced workouts for overall health and stress relief';

  @override
  String get goalFlexibility => 'Flexibility';

  @override
  String get goalFlexibilityDescription =>
      'Improve range of motion with stretching and mobility';

  @override
  String get goalSports => 'Sports Performance';

  @override
  String get goalSportsDescription =>
      'Boost athletic ability with power and agility training';

  @override
  String get lastSevenDays => 'Last 7 days';

  @override
  String get trainingPlan => 'Training Plan';

  @override
  String get sessionsPerWeek => 'Sessions per week';

  @override
  String get sessionDuration => 'Session duration';

  @override
  String get preferredTime => 'Preferred time';

  @override
  String get recommendedTime => 'Recommended time';

  @override
  String get methodologyMix => 'Methodology mix';

  @override
  String get pastWeeks => 'Past weeks';

  @override
  String get weeklyTarget => 'Weekly Target';

  @override
  String daysLeft(int count) {
    return '$count days left';
  }

  @override
  String get recommended => 'Recommended';

  @override
  String get duration => 'Duration';

  @override
  String get familyHorizontalPush => 'Push';

  @override
  String get familyHorizontalPull => 'Pull';

  @override
  String get familyVerticalPush => 'Overhead';

  @override
  String get familyVerticalPull => 'Pull-up';

  @override
  String get familySquat => 'Squat';

  @override
  String get familyHinge => 'Hinge';

  @override
  String get familyCore => 'Core';

  @override
  String get familyCarry => 'Carry';

  @override
  String get familyCardio => 'Cardio';

  @override
  String get familyMobility => 'Mobility';

  @override
  String get familyBalance => 'Balance';

  @override
  String get trainingQuality => 'How did you like this training?';

  @override
  String get trainingQualityHint => 'Helps us evaluate AI training quality';

  @override
  String get qualityReasonHint => 'What could be improved?';

  @override
  String get good => 'Good';

  @override
  String get bad => 'Bad';

  @override
  String get loadingMsg1 => 'Analyzing your profile...';

  @override
  String get loadingMsg2 => 'Selecting exercises...';

  @override
  String get loadingMsg3 => 'Building your routine...';

  @override
  String get loadingMsg4 => 'Calculating training volume...';

  @override
  String get loadingMsg5 => 'Optimizing rest intervals...';

  @override
  String get loadingMsg6 => 'Cross-referencing exercise research...';

  @override
  String get loadingMsg7 => 'Balancing muscle groups...';

  @override
  String get loadingMsg8 => 'Crafting progression path...';

  @override
  String get loadingMsg9 => 'Fine-tuning intensity...';

  @override
  String get loadingMsg10 => 'Reviewing movement patterns...';

  @override
  String get loadingMsg11 => 'Assessing recovery needs...';

  @override
  String get loadingMsg12 => 'Picking exercise variations...';

  @override
  String get loadingMsg13 => 'Structuring training blocks...';

  @override
  String get loadingMsg14 => 'Timing work intervals...';

  @override
  String get loadingMsg15 => 'Applying exercise science...';

  @override
  String get loadingMsg16 => 'Designing warm-up sequence...';

  @override
  String get loadingMsg18 => 'Evaluating load distribution...';

  @override
  String get loadingMsg19 => 'Personalizing your session...';

  @override
  String get loadingMsg20 => 'Almost ready...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Optimizing for $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Adapting around your injuries...';

  @override
  String get loadingMsgFavorites => 'Prioritizing your favorite exercises...';

  @override
  String get loadingMsgConditions => 'Adapting for your conditions...';

  @override
  String loadingMsgMethodology(String methodology) {
    return 'Designing a $methodology session...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Training with $type...';
  }

  @override
  String get loadingMsgPartners => 'Coordinating partner workout...';

  @override
  String loadingMsgGym(String gym) {
    return 'Loading $gym equipment...';
  }

  @override
  String get loadingMsgHistory => 'Analyzing your recent sessions...';

  @override
  String get loadingRetryMsg1 => 'hmm, that didn\'t come out right — retrying';

  @override
  String get loadingRetryMsg2 => 'let me try that again...';

  @override
  String get loadingRetryMsg3 => 'not quite — giving it another shot';

  @override
  String get loadingRetryMsg4 => 'one more try, hang tight';

  @override
  String get loadingRetryMsg5 => 'oops, recalibrating...';

  @override
  String get loadingRetryMsg6 => 'almost had it — trying again';

  @override
  String nSelected(int count) {
    return '$count selected';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return 'Delete $count trainings?';
  }

  @override
  String get trainingsDeletedSuccessfully => 'Trainings deleted successfully';

  @override
  String get shareByLink => 'Share Link';

  @override
  String get addToMyTrainings => 'Add to My Trainings';

  @override
  String get goToTraining => 'Go to Training';

  @override
  String sharedBy(String name) {
    return 'Shared by $name';
  }

  @override
  String get linkCopied => 'Link copied to clipboard';

  @override
  String get trainingNotFound => 'Training not found';

  @override
  String get trainingAddedSuccessfully => 'Training added successfully';

  @override
  String get failedToAddTraining => 'Failed to add training';

  @override
  String get loginToAdd => 'Log in to add this training';

  @override
  String get pendingFeedbacks => 'Pending feedbacks';

  @override
  String get pendingFeedbacksDescription =>
      'Some of your trainings are marked as complete but have no feedback from you. Feedback helps improve your future training recommendations.';

  @override
  String get equipmentPartner => 'Partner';

  @override
  String get equipmentBalanceBoard => 'Balance Board';

  @override
  String get equipmentBand => 'Band';

  @override
  String get equipmentBarbell => 'Barbell';

  @override
  String get equipmentBench => 'Bench';

  @override
  String get equipmentBox => 'Box';

  @override
  String get equipmentBosuBall => 'Bosu Ball';

  @override
  String get equipmentCable => 'Cable';

  @override
  String get equipmentDipStation => 'Dip Station';

  @override
  String get equipmentDumbbell => 'Dumbbell';

  @override
  String get equipmentEllipticalMachine => 'Elliptical Machine';

  @override
  String get equipmentEzBarbell => 'EZ Barbell';

  @override
  String get equipmentHammer => 'Hammer';

  @override
  String get equipmentKettlebell => 'Kettlebell';

  @override
  String get equipmentMedicineBall => 'Medicine Ball';

  @override
  String get equipmentOlympicBarbell => 'Olympic Barbell';

  @override
  String get equipmentPullUpBar => 'Pull-up Bar';

  @override
  String get equipmentResistanceBand => 'Resistance Band';

  @override
  String get equipmentRings => 'Rings';

  @override
  String get equipmentRoller => 'Roller';

  @override
  String get equipmentRope => 'Rope';

  @override
  String get equipmentRowingMachine => 'Rowing Machine';

  @override
  String get equipmentSkiergMachine => 'SkiErg Machine';

  @override
  String get equipmentSmithMachine => 'Smith Machine';

  @override
  String get equipmentStabilityBall => 'Stability Ball';

  @override
  String get equipmentStationaryBike => 'Stationary Bike';

  @override
  String get equipmentStepmillMachine => 'Stepmill Machine';

  @override
  String get equipmentTire => 'Tire';

  @override
  String get equipmentTreadmill => 'Treadmill';

  @override
  String get equipmentTrapBar => 'Trap Bar';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Upper Body Ergometer';

  @override
  String get equipmentWheelRoller => 'Ab Wheel';

  @override
  String get muscleChest => 'Chest';

  @override
  String get muscleBack => 'Back';

  @override
  String get muscleShoulders => 'Shoulders';

  @override
  String get muscleArms => 'Arms';

  @override
  String get muscleCore => 'Core';

  @override
  String get muscleGlutes => 'Glutes';

  @override
  String get muscleLegs => 'Legs';

  @override
  String get modifierWeightedVest => 'Weighted Vest';

  @override
  String get modifierParallettes => 'Parallettes';

  @override
  String get modifierAnkleWeights => 'Ankle Weights';

  @override
  String get modifierDipBelt => 'Dip Belt';

  @override
  String get modifierPushUpBars => 'Push-up Bars';

  @override
  String get modifierResistanceBands => 'Resistance Bands';

  @override
  String get modifierWeight => 'Weight';

  @override
  String get modifierWristWeights => 'Wrist Weights';

  @override
  String get healthData => 'Health Data';

  @override
  String get healthConnected => 'Connected';

  @override
  String get healthSynchronizing => 'Synchronizing...';

  @override
  String get healthSynchronized => 'Synchronized';

  @override
  String get healthSynchronize => 'Synchronize now';

  @override
  String get healthNotConnected => 'Not connected';

  @override
  String get healthNativeOnly => 'Available on iOS and Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Building your personal baselines ($days/14 days)';
  }

  @override
  String get healthSyncNoData => 'No health data found on device';

  @override
  String get healthSyncFailed => 'Sync failed';

  @override
  String healthSyncFailedDetail(String error) {
    return 'Data read from device but upload failed: $error';
  }

  @override
  String get healthSyncTypeFull => 'Full';

  @override
  String get healthSyncTypeIncremental => 'Incremental';

  @override
  String healthSourceData(int metrics, int sessions) {
    return '$metrics metrics · $sessions sessions';
  }

  @override
  String get healthBackend => 'Backend';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days days · $sessions sessions';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Disconnect & Delete Data';

  @override
  String get healthDisconnectConfirmation =>
      'Disconnect health data? All synced health data will be deleted. This cannot be undone.';

  @override
  String get healthDisconnectedSuccessfully => 'Health data disconnected';

  @override
  String get failedToDisconnectHealth => 'Failed to disconnect health data';

  @override
  String get healthConnect => 'Connect';

  @override
  String get healthMetrics => 'Health Metrics';

  @override
  String get healthAdjustment => 'Health Adjustment';

  @override
  String get healthPermissionsTitle => 'Connect Your Wearable';

  @override
  String get healthPermissionsDescription =>
      'Vigor reads your health data to personalize your workouts. Better sleep data, recovery metrics, and activity history mean smarter training recommendations.';

  @override
  String get healthPermissionsReadOnly => 'Height & weight sync with Health';

  @override
  String get healthPermissionsSleep => 'Sleep duration and stages';

  @override
  String get healthPermissionsHrv => 'Heart rate variability (HRV)';

  @override
  String get healthPermissionsRhr => 'Resting heart rate';

  @override
  String get healthPermissionsSteps => 'Daily steps';

  @override
  String get healthPermissionsWorkouts => 'Workout sessions and heart rate';

  @override
  String get healthPermissionsGrant => 'Connect Health Data';

  @override
  String get healthPermissionsSkip => 'Not now';

  @override
  String get healthPermissionsGranted => 'Health data connected';

  @override
  String get healthPermissionsDenied => 'Permissions were not granted';

  @override
  String get healthOnboardingTitle => 'Connect your wearable';

  @override
  String get healthOnboardingDescription =>
      'Connect your health data and Vigor will adapt your training to how you sleep, recover, and move.';

  @override
  String get healthOnboardingConnect => 'Connect';

  @override
  String get healthOnboardingDismiss => 'Maybe later';

  @override
  String get readinessTitle => 'Today\'s readiness';

  @override
  String get readinessGreen => 'Train today!';

  @override
  String get readinessYellow => 'Go easy today';

  @override
  String get readinessRed => 'Rest — you\'re drained';

  @override
  String get readinessWellDone => 'Well done today!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Well done — you\'ve already trained today, and recovery looks solid.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Well done — you\'ve already trained today. Recovery is not complete yet.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Well done — you\'ve already trained today. Recovery is low, so rest now.';

  @override
  String get readinessMetricSleep => 'Sleep';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'Resting HR';

  @override
  String get readinessMetricBaseline => 'Baseline';

  @override
  String get readinessMetricAvg7Days => '7-day avg';

  @override
  String get readinessMetricLoad => 'Recent load';

  @override
  String get readinessLoadVigor => 'Vigor sessions';

  @override
  String get readinessLoadExternal => 'External activities';

  @override
  String get readinessLast3Days => 'Last 3 days';

  @override
  String get readinessLast7Days => 'Last 7 days';

  @override
  String get readinessSummaryGreen =>
      'You\'re ready to train today — recovery looks solid.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'You\'re ready to train today, even though $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Take it easy today: recovery is not complete.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Take it easy today: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Better to rest today: recovery is not enough.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Better to rest today: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'sleep was a little short';

  @override
  String get readinessDriverSleepStrong => 'you slept poorly';

  @override
  String get readinessDriverHrvMild => 'heart rate variability is a little low';

  @override
  String get readinessDriverHrvStrong => 'heart rate variability is low';

  @override
  String get readinessDriverRhrMild => 'resting heart rate is a little high';

  @override
  String get readinessDriverRhrStrong => 'resting heart rate is high';

  @override
  String get readinessDriverLoad =>
      'the load of the last few days was demanding';

  @override
  String get healthInstallHcTitle => 'Health Connect Required';

  @override
  String get healthInstallHcDescription =>
      'Health Connect is needed to sync your wearable data. Install it from the Play Store to continue.';

  @override
  String get healthInstallHc => 'Install Health Connect';

  @override
  String get heartRate => 'Heart Rate';

  @override
  String get avgHr => 'Avg HR';

  @override
  String get maxHr => 'Max HR';

  @override
  String get bpm => 'bpm';

  @override
  String get hrZones => 'HR Zones';

  @override
  String get hrZone1 => 'Zone 1';

  @override
  String get hrZone2 => 'Zone 2';

  @override
  String get hrZone3 => 'Zone 3';

  @override
  String get hrZone4 => 'Zone 4';

  @override
  String get hrZone5 => 'Zone 5';

  @override
  String get healthDailySleep => 'Sleep';

  @override
  String get healthDailyRestingHr => 'Resting HR';

  @override
  String get healthDailyHrv => 'HRV';

  @override
  String get healthDailySteps => 'Steps';

  @override
  String get healthDailyCalories => 'Calories';

  @override
  String get healthDailyNoData => 'No health data yet';

  @override
  String get externalWorkout => 'External Workout';

  @override
  String get exerciseTypeRunning => 'Running';

  @override
  String get exerciseTypeWalking => 'Walking';

  @override
  String get exerciseTypeBiking => 'Cycling';

  @override
  String get exerciseTypeYoga => 'Yoga';

  @override
  String get exerciseTypeSwimming => 'Swimming';

  @override
  String get exerciseTypeHiking => 'Hiking';

  @override
  String get exerciseTypeStrengthTraining => 'Strength Training';

  @override
  String get exerciseTypeFunctionalStrengthTraining => 'Functional Training';

  @override
  String get exerciseTypeTraditionalStrengthTraining => 'Strength Training';

  @override
  String get exerciseTypeRunningTreadmill => 'Treadmill';

  @override
  String get exerciseTypeBikingStationary => 'Stationary Bike';

  @override
  String get exerciseTypeWalkingTreadmill => 'Treadmill Walk';

  @override
  String get exerciseTypeRowing => 'Rowing';

  @override
  String get exerciseTypePilates => 'Pilates';

  @override
  String get exerciseTypeDancing => 'Dancing';

  @override
  String get exerciseTypeElliptical => 'Elliptical';

  @override
  String get exerciseTypeStairClimbing => 'Stair Climbing';

  @override
  String get exerciseTypeOther => 'Workout';

  @override
  String get appLogs => 'App Logs';

  @override
  String get viewLogs => 'View Logs';

  @override
  String get exportLogs => 'Export Logs';

  @override
  String get clearLogs => 'Clear Logs';

  @override
  String get noLogsYet => 'No logs recorded yet';

  @override
  String get logsCleared => 'Logs cleared';

  @override
  String logEntries(int count) {
    return '$count log entries';
  }

  @override
  String get generateSession => 'Generate Session';

  @override
  String get flowSession => 'Flow Session';

  @override
  String get flowSessionDescription =>
      'Yoga, stretching & mobility for recovery and wellbeing';

  @override
  String get loadingMsgFlow1 => 'Targeting your recently trained muscles...';

  @override
  String get loadingMsgFlow2 => 'Designing your recovery flow...';

  @override
  String get loadingMsgFlow3 => 'Selecting holds for your mobility needs...';

  @override
  String get loadingMsgFlow4 => 'Checking for injury-safe movements...';

  @override
  String get loadingMsgFlow5 => 'Curating your mindful movement sequence...';

  @override
  String get noFlowSessionsYet => 'No flow sessions yet';

  @override
  String get generateFirstFlow =>
      'Generate your first flow session to start recovering and stretching.';

  @override
  String get exerciseTypeAmericanFootball => 'American Football';

  @override
  String get exerciseTypeArchery => 'Archery';

  @override
  String get exerciseTypeAustralianFootball => 'Australian Football';

  @override
  String get exerciseTypeBadminton => 'Badminton';

  @override
  String get exerciseTypeBaseball => 'Baseball';

  @override
  String get exerciseTypeBasketball => 'Basketball';

  @override
  String get exerciseTypeBoxing => 'Boxing';

  @override
  String get exerciseTypeCardioDance => 'Cardio Dance';

  @override
  String get exerciseTypeCricket => 'Cricket';

  @override
  String get exerciseTypeCrossCountrySkiing => 'Cross-Country Skiing';

  @override
  String get exerciseTypeCurling => 'Curling';

  @override
  String get exerciseTypeDownhillSkiing => 'Downhill Skiing';

  @override
  String get exerciseTypeFencing => 'Fencing';

  @override
  String get exerciseTypeGolf => 'Golf';

  @override
  String get exerciseTypeGymnastics => 'Gymnastics';

  @override
  String get exerciseTypeHandball => 'Handball';

  @override
  String get exerciseTypeHighIntensityIntervalTraining => 'HIIT';

  @override
  String get exerciseTypeHockey => 'Hockey';

  @override
  String get exerciseTypeJumpRope => 'Jump Rope';

  @override
  String get exerciseTypeKickboxing => 'Kickboxing';

  @override
  String get exerciseTypeMartialArts => 'Martial Arts';

  @override
  String get exerciseTypeRacquetball => 'Racquetball';

  @override
  String get exerciseTypeRugby => 'Rugby';

  @override
  String get exerciseTypeSailing => 'Sailing';

  @override
  String get exerciseTypeSkating => 'Skating';

  @override
  String get exerciseTypeSnowboarding => 'Snowboarding';

  @override
  String get exerciseTypeSoccer => 'Soccer';

  @override
  String get exerciseTypeSoftball => 'Softball';

  @override
  String get exerciseTypeSquash => 'Squash';

  @override
  String get exerciseTypeTableTennis => 'Table Tennis';

  @override
  String get exerciseTypeTennis => 'Tennis';

  @override
  String get exerciseTypeVolleyball => 'Volleyball';

  @override
  String get exerciseTypeWaterPolo => 'Water Polo';

  @override
  String get exerciseTypeBarre => 'Barre';

  @override
  String get exerciseTypeBowling => 'Bowling';

  @override
  String get exerciseTypeClimbing => 'Climbing';

  @override
  String get exerciseTypeCooldown => 'Cooldown';

  @override
  String get exerciseTypeCoreTraining => 'Core Training';

  @override
  String get exerciseTypeCrossTraining => 'Cross Training';

  @override
  String get exerciseTypeDiscSports => 'Disc Sports';

  @override
  String get exerciseTypeEquestrianSports => 'Equestrian Sports';

  @override
  String get exerciseTypeFishing => 'Fishing';

  @override
  String get exerciseTypeFitnessGaming => 'Fitness Gaming';

  @override
  String get exerciseTypeFlexibility => 'Flexibility';

  @override
  String get exerciseTypeHandCycling => 'Hand Cycling';

  @override
  String get exerciseTypeHunting => 'Hunting';

  @override
  String get exerciseTypeLacrosse => 'Lacrosse';

  @override
  String get exerciseTypeMindAndBody => 'Mind and Body';

  @override
  String get exerciseTypeMixedCardio => 'Mixed Cardio';

  @override
  String get exerciseTypePaddleSports => 'Paddle Sports';

  @override
  String get exerciseTypePickleball => 'Pickleball';

  @override
  String get exerciseTypePlay => 'Play';

  @override
  String get exerciseTypePreparationAndRecovery => 'Recovery';

  @override
  String get exerciseTypeSnowSports => 'Snow Sports';

  @override
  String get exerciseTypeSocialDance => 'Social Dance';

  @override
  String get exerciseTypeStairs => 'Stairs';

  @override
  String get exerciseTypeStepTraining => 'Step Training';

  @override
  String get exerciseTypeSurfing => 'Surfing';

  @override
  String get exerciseTypeTaiChi => 'Tai Chi';

  @override
  String get exerciseTypeTrackAndField => 'Track and Field';

  @override
  String get exerciseTypeWaterFitness => 'Water Fitness';

  @override
  String get exerciseTypeWaterSports => 'Water Sports';

  @override
  String get exerciseTypeWheelchairRunPace => 'Wheelchair Run';

  @override
  String get exerciseTypeWheelchairWalkPace => 'Wheelchair Walk';

  @override
  String get exerciseTypeWrestling => 'Wrestling';

  @override
  String get exerciseTypeUnderwaterDiving => 'Underwater Diving';

  @override
  String get exerciseTypeCalisthenics => 'Calisthenics';

  @override
  String get exerciseTypeFrisbeeDisc => 'Frisbee';

  @override
  String get exerciseTypeGuidedBreathing => 'Breathing';

  @override
  String get exerciseTypeIceSkating => 'Ice Skating';

  @override
  String get exerciseTypeParagliding => 'Paragliding';

  @override
  String get exerciseTypeRockClimbing => 'Rock Climbing';

  @override
  String get exerciseTypeRowingMachine => 'Rowing Machine';

  @override
  String get exerciseTypeScubaDiving => 'Scuba Diving';

  @override
  String get exerciseTypeSkiing => 'Skiing';

  @override
  String get exerciseTypeSnowshoeing => 'Snowshoeing';

  @override
  String get exerciseTypeStairClimbingMachine => 'Stair Machine';

  @override
  String get exerciseTypeSwimmingOpenWater => 'Open Water Swimming';

  @override
  String get exerciseTypeSwimmingPool => 'Pool Swimming';

  @override
  String get exerciseTypeWeightlifting => 'Weightlifting';

  @override
  String get exerciseTypeWheelchair => 'Wheelchair';

  @override
  String get trajectory => 'Trajectory';

  @override
  String get refine => 'Refine';

  @override
  String get refineDescription =>
      'Describe what to change. Everything else stays as it is.';

  @override
  String get refinePromptHint =>
      'e.g., Replace the squats with pull-ups, make it shorter';

  @override
  String get aiUnavailableDuringCalibration =>
      'Not available yet — AI features unlock once calibration is complete';

  @override
  String get failedToRefineTraining => 'Failed to refine training';

  @override
  String get stack => 'Stack';

  @override
  String get parentTraining => 'Parent training';

  @override
  String get childTraining => 'Child training';

  @override
  String get gymPrompt => 'Gym Prompt';

  @override
  String get gymPromptHint =>
      'Standing guidance for this gym, e.g. start with 5 minutes on the treadmill';

  @override
  String get useGymPrompt => 'Use gym prompt';

  @override
  String get muscleChallengeTitle => 'How challenged was each muscle?';

  @override
  String get muscleChallengeBarely => 'Barely';

  @override
  String get muscleChallengeRight => 'Just right';

  @override
  String get muscleChallengeLimit => 'At limit';

  @override
  String get jointPainTitle => 'Anything hurt?';

  @override
  String get stillSoreTitle => 'Still sore from last session?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Final check failed: $reason. Restarting from $node (attempt $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'a signalled risk is not mitigated in the program';

  @override
  String get finalizationReasonAdherence =>
      'an explicit element of your request is missing or contradicted';

  @override
  String get finalizationReasonCopyTruth =>
      'the session description claims something the program does not deliver';

  @override
  String get finalizationReasonCoherence =>
      'the session structure is incoherent';

  @override
  String get finalizationReasonGate =>
      'the program breaks a hard constraint (equipment, exclusion or contraindication)';

  @override
  String get generationNodeDeriveParams => 'request planning';

  @override
  String get generationNodeAnalyzeRecovery => 'recovery analysis';

  @override
  String get generationNodeReviewHistory => 'history review';

  @override
  String get generationNodeCheckConstraints => 'constraint check';

  @override
  String get generationNodePickType => 'type choice';

  @override
  String get generationNodePickStrategy => 'strategy choice';

  @override
  String get generationNodeTargetMuscles => 'muscle targeting';

  @override
  String get generationNodeSelectExercises => 'exercise selection';

  @override
  String get generationNodeProgramLoad => 'load programming';

  @override
  String get generationNodeWriteCopy => 'session description';

  @override
  String get sessionModeMobility => 'Mobility';

  @override
  String get signInWithEmail => 'Sign in with email';

  @override
  String get createAccount => 'Create account';

  @override
  String get haveAuthLink => 'I have a link from an email';

  @override
  String get emailLabel => 'Email';

  @override
  String get passwordLabel => 'Password';

  @override
  String get confirmPasswordLabel => 'Confirm password';

  @override
  String get currentPasswordLabel => 'Current password';

  @override
  String get newPasswordLabel => 'New password';

  @override
  String get signInAction => 'Sign in';

  @override
  String get forgotPassword => 'Forgot your password?';

  @override
  String get invalidCredentials => 'Email or password not recognized.';

  @override
  String get passwordLengthRule => 'Use 12 to 128 characters.';

  @override
  String get passwordMismatch => 'Passwords do not match.';

  @override
  String get passwordEqualsEmail =>
      'Password must differ from your email name.';

  @override
  String get invalidEmail => 'Enter a valid email address.';

  @override
  String get checkMailTitle => 'Check your email';

  @override
  String get checkMailBody =>
      'If the address can receive mail, a message is on its way. Open the link in it to continue.';

  @override
  String get resendEmail => 'Send again';

  @override
  String get resendSent =>
      'Request sent. Wait a few minutes before asking again.';

  @override
  String get resetPasswordTitle => 'Reset password';

  @override
  String get sendResetLink => 'Send reset link';

  @override
  String get backToSignIn => 'Back to sign in';

  @override
  String get verifyEmailTitle => 'Verify your email';

  @override
  String get verifyEmailBody =>
      'Tap the button to confirm this address and finish creating your account.';

  @override
  String get verifyEmailAction => 'Verify email';

  @override
  String get verifyEmailDone => 'Email verified. Sign in to continue.';

  @override
  String get alreadyRegisteredNotice =>
      'This address already has an account. Sign in instead.';

  @override
  String get resetLinkBody =>
      'Choose a new password. Every signed-in session will be signed out.';

  @override
  String get resetPasswordAction => 'Set new password';

  @override
  String get resetPasswordDone =>
      'Password updated. Sign in with the new password.';

  @override
  String get authLinkInvalid =>
      'This link is invalid or expired. Request a new one.';

  @override
  String get pasteLinkTitle => 'Paste the link';

  @override
  String get pasteLinkHint => 'Link from the email';

  @override
  String get pasteLinkAction => 'Open link';

  @override
  String get pasteLinkInvalid => 'That does not look like a Vigor email link.';

  @override
  String get showPassword => 'Show password';

  @override
  String get hidePassword => 'Hide password';

  @override
  String get accountSection => 'Account';

  @override
  String get signInMethods => 'Sign-in methods';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'Email and password';

  @override
  String get verifiedLabel => 'Verified';

  @override
  String get noPasswordSet => 'No password set';

  @override
  String get passwordSet => 'Password set';

  @override
  String get setPasswordAction => 'Set password';

  @override
  String get changePasswordAction => 'Change password';

  @override
  String get linkGoogleAction => 'Link Google';

  @override
  String get googleLinked => 'Google linked.';

  @override
  String get linkDifferentEmailTitle => 'Different email address';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'The Google account uses $googleEmail, while this account uses $accountEmail. Link it anyway?';
  }

  @override
  String get linkGoogleConflict =>
      'That Google account is linked to another account.';

  @override
  String get freshSignInRequired =>
      'Sign in again, then set your password right away.';

  @override
  String get passwordUpdated => 'Password updated.';

  @override
  String get genericAuthError => 'Something went wrong. Try again.';

  @override
  String get registrationsDisabled =>
      'Registrations are closed. Sign in with an existing account.';

  @override
  String get identitiesLoadError => 'Sign-in methods could not be loaded.';

  @override
  String get retryAction => 'Retry';

  @override
  String get linkGoogleConfirmAction => 'Link anyway';

  @override
  String get overrideValues => 'Edit performed values';

  @override
  String get revertOverride => 'Revert';

  @override
  String get revertAllOverrides => 'Revert all';

  @override
  String get ratingRefersToProposed =>
      'Rate the initially proposed dose, not the dose you performed.';

  @override
  String proposedDose(String dose) {
    return 'Proposed: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Performed: $dose';
  }

  @override
  String get plansTitle => 'Trainer plans';

  @override
  String get addPlan => 'Add plan';

  @override
  String get noPlansYet => 'No trainer plans yet';

  @override
  String get planArchived => 'Archived';

  @override
  String get planArchive => 'Archive';

  @override
  String get planUnarchive => 'Restore';

  @override
  String planNextDay(String label) {
    return 'Next: $label';
  }

  @override
  String planDaysCount(int count) {
    return '$count days';
  }

  @override
  String get planBuilderTitle => 'New trainer plan';

  @override
  String get planEditTitle => 'Edit trainer plan';

  @override
  String get planName => 'Plan name';

  @override
  String get planNamePlaceholder => 'e.g. Strength block A';

  @override
  String get planAddDay => 'Add day';

  @override
  String get planRemoveDay => 'Remove day';

  @override
  String get planDayLabel => 'Day label';

  @override
  String get planDayLabelPlaceholder => 'e.g. Legs';

  @override
  String get planWorkArea => 'Work';

  @override
  String get planAddWorkSection => 'Add work section';

  @override
  String get planWorkSectionLabel => 'Section label (optional)';

  @override
  String get planAddBlock => 'Add block';

  @override
  String get planBlockRepeats => 'Repeats';

  @override
  String get planBlockRestSeconds => 'Rest between repeats (s, optional)';

  @override
  String get planAddExercise => 'Add exercise';

  @override
  String get planAddAlternative => 'Add alternative (OR)';

  @override
  String get planAlternativeOr => 'or';

  @override
  String get planRemove => 'Remove';

  @override
  String get planWeightOptional => 'Prescribed weight (kg, optional)';

  @override
  String get planRestOptionalSeconds => 'Rest after exercise (s, optional)';

  @override
  String get planRecapTitle => 'Plan recap';

  @override
  String get planRecapEdit => 'Back to edit';

  @override
  String get planConfirmSave => 'Confirm and save';

  @override
  String get planSaved => 'Plan saved';

  @override
  String get planSaveFailed => 'Failed to save plan';

  @override
  String get planValidationName => 'Give the plan a name';

  @override
  String get planValidationDayEmpty => 'Every day needs at least one block';

  @override
  String get planValidationBlockEmpty =>
      'Every block needs at least one exercise';

  @override
  String get planValidationDose => 'Set reps or duration for every exercise';

  @override
  String get planRestByVigor => 'Rest set by Vigor';

  @override
  String get planMode => 'Plan';

  @override
  String get planSelectPlan => 'Trainer plan';

  @override
  String get planNoPlansAvailable =>
      'No active trainer plans. Create one in your profile.';

  @override
  String get planSelectDay => 'Day';

  @override
  String planProposedDay(String label) {
    return 'Proposed: $label';
  }

  @override
  String get planPostponeTitle => 'Postpone this plan day?';

  @override
  String planPostponeMessage(int score) {
    return 'Readiness is low ($score). The plan day stays queued: try a custom session or mobility today instead.';
  }

  @override
  String get planPostponeCustom => 'Custom session';

  @override
  String get planPostponeMobility => 'Mobility';

  @override
  String get planDeviationsTitle => 'Plan deviations';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise replaced by $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise skipped';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise swapped for $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Equipment unavailable';

  @override
  String get planDeviationReasonSafety => 'Safety';

  @override
  String get swapExercise => 'Swap exercise';

  @override
  String get revertSwap => 'Revert swap';

  @override
  String proposedExercise(String exercise) {
    return 'Proposed: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Feedback swap';

  @override
  String get methodologyPlan => 'Trainer plan';

  @override
  String get planCatalogEmpty => 'No exercises match your search';

  @override
  String get planCatalogLoadFailed => 'Failed to load the exercise catalog';

  @override
  String get planEmptyArea => 'Empty';

  @override
  String get planMoveUp => 'Move up';

  @override
  String get planMoveDown => 'Move down';

  @override
  String get planArchivedSuccessfully => 'Plan archived';

  @override
  String get planUnarchivedSuccessfully => 'Plan restored';

  @override
  String get planImport => 'Import plan';

  @override
  String get planImportedSuccessfully => 'Plan imported';

  @override
  String get planImportFailed => 'Failed to import plan';

  @override
  String get planShareFailed => 'Failed to share plan';
}
