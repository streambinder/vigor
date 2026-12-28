// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for German (`de`).
class AppLocalizationsDe extends AppLocalizations {
  AppLocalizationsDe([String locale = 'de']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Startseite';

  @override
  String get navActivity => 'Aktivität';

  @override
  String get navProfile => 'Profil';

  @override
  String get storageErrorTitle => 'Vigor - Speicherfehler';

  @override
  String get storageUnavailable => 'Speicher nicht verfügbar';

  @override
  String get storageErrorMessage =>
      'Sicherer Speicher erforderlich. Prüfe die Einstellungen.';

  @override
  String get signInWithGoogle => 'Mit Google anmelden';

  @override
  String get signingIn => 'Anmeldung läuft...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Google Sign In konnte nicht initialisiert werden';

  @override
  String signInError(String message) {
    return 'Anmeldefehler: $message';
  }

  @override
  String get googleSignInFailed => 'Google-Anmeldung fehlgeschlagen';

  @override
  String get failedToGetAuthToken =>
      'Authentifizierungstoken konnte nicht abgerufen werden';

  @override
  String errorProcessingSignIn(String message) {
    return 'Fehler bei der Verarbeitung der Anmeldung: $message';
  }

  @override
  String get googleSignInInitializing =>
      'Google Sign In wird noch initialisiert...';

  @override
  String get readyToTrain => 'Bereit zum Trainieren?';

  @override
  String get generateTrainingDescription =>
      'Erstelle ein Training für deine Ziele';

  @override
  String get generateTraining => 'Training Erstellen';

  @override
  String get refresh => 'Aktualisieren';

  @override
  String get logout => 'Abmelden';

  @override
  String get userDataRefreshed => 'Benutzerdaten aktualisiert';

  @override
  String get editProfile => 'Profil Bearbeiten';

  @override
  String get settings => 'Einstellungen';

  @override
  String get other => 'Sonstiges';

  @override
  String get deleteGym => 'Fitnessstudio Löschen';

  @override
  String deleteGymConfirmation(String name) {
    return '\"$name\" löschen?';
  }

  @override
  String get cancel => 'Abbrechen';

  @override
  String get delete => 'Löschen';

  @override
  String get logoutConfirmation => 'Abmelden?';

  @override
  String get deleteAccount => 'Konto Löschen';

  @override
  String get deleteAccountConfirmation =>
      'Konto löschen? Nicht rückgängig zu machen.';

  @override
  String get accountDeletedSuccessfully => 'Konto erfolgreich gelöscht';

  @override
  String get failedToDeleteAccount => 'Konto konnte nicht gelöscht werden';

  @override
  String get failedToLoadGyms => 'Fitnessstudios konnten nicht geladen werden';

  @override
  String get gymAddedSuccessfully => 'Fitnessstudio erfolgreich hinzugefügt';

  @override
  String get failedToAddGym => 'Fitnessstudio konnte nicht hinzugefügt werden';

  @override
  String get gymUpdatedSuccessfully => 'Fitnessstudio erfolgreich aktualisiert';

  @override
  String get failedToUpdateGym =>
      'Fitnessstudio konnte nicht aktualisiert werden';

  @override
  String get gymDeletedSuccessfully => 'Fitnessstudio erfolgreich gelöscht';

  @override
  String get failedToDeleteGym => 'Fitnessstudio konnte nicht gelöscht werden';

  @override
  String get birthdate => 'Geburtsdatum';

  @override
  String get gender => 'Geschlecht';

  @override
  String get language => 'Sprache';

  @override
  String get height => 'Größe';

  @override
  String get weight => 'Gewicht';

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
  String get goals => 'Ziele';

  @override
  String get injuries => 'Verletzungen';

  @override
  String get limitations => 'Einschränkungen';

  @override
  String get conditions => 'Beschwerden';

  @override
  String get favorites => 'Favoriten';

  @override
  String get personalDetails => 'Persönliche Daten';

  @override
  String get healthAndGoals => 'Gesundheit & Ziele';

  @override
  String get exercises => 'Übungen';

  @override
  String get equipment => 'Ausrüstung';

  @override
  String startedDate(String date) {
    return 'Beginn: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Jahr: $year';
  }

  @override
  String get myGyms => 'Fitnessstudios';

  @override
  String get addGym => 'Fitnessstudio Hinzufügen';

  @override
  String get noGymsAddedYet => 'Noch keine Fitnessstudios hinzugefügt';

  @override
  String get addYourFirstGym => 'Füge Dein Erstes Fitnessstudio Hinzu';

  @override
  String get removeDefault => 'Standard Entfernen';

  @override
  String get setAsDefault => 'Als Standard Festlegen';

  @override
  String get edit => 'Bearbeiten';

  @override
  String get quickActions => 'Schnellaktionen';

  @override
  String get dangerZone => 'Gefahrenzone';

  @override
  String get completeYourProfile => 'Vervollständige Dein Profil';

  @override
  String get updateYourProfileInfo => 'Aktualisiere dein Profil unten.';

  @override
  String get pleaseCompleteProfile =>
      'Profil vervollständigen. * = Pflichtfeld.';

  @override
  String get firstName => 'Vorname';

  @override
  String get lastName => 'Nachname';

  @override
  String get birthDate => 'Geburtsdatum';

  @override
  String get male => 'Männlich';

  @override
  String get female => 'Weiblich';

  @override
  String get selectLanguage => 'Sprache auswählen';

  @override
  String get heightCm => 'Größe (cm)';

  @override
  String get weightKg => 'Gewicht (kg)';

  @override
  String get required => 'Erforderlich';

  @override
  String get invalid => 'Ungültig';

  @override
  String get pleaseSelectBirthDate => 'Bitte wähle dein Geburtsdatum';

  @override
  String get pleaseAddAtLeastOneGoal => 'Bitte füge mindestens ein Ziel hinzu';

  @override
  String get pleaseSelectLanguage => 'Bitte wähle deine Sprache';

  @override
  String get addAGoal => 'Ziel hinzufügen';

  @override
  String get injuryDescription => 'Verletzungsbeschreibung';

  @override
  String get year => 'Jahr';

  @override
  String get addALimitation => 'Einschränkung hinzufügen';

  @override
  String get addACondition => 'Beschwerde hinzufügen';

  @override
  String get favoriteExercisesHint => 'z.B. Kniebeugen, Klimmzüge, Laufen';

  @override
  String get favoriteEquipmentHint =>
      'z.B. Kurzhanteln, Langhantel, Kettlebell';

  @override
  String get saveChanges => 'Änderungen Speichern';

  @override
  String get saveProfile => 'Profil Speichern';

  @override
  String get optionalLeaveEmpty => '(Optional)';

  @override
  String get optionalExercisesPrefer => '(Optional)';

  @override
  String get optionalEquipmentPrefer => '(Optional)';

  @override
  String get optionalWorkoutTypesPrefer => '(Optional)';

  @override
  String get favoriteExercises => 'Lieblingsübungen';

  @override
  String get favoriteEquipment => 'Lieblingsausrüstung';

  @override
  String get favoriteWorkoutTypes => 'Bevorzugte Trainingsarten';

  @override
  String get workoutTypeStrength => 'Kraft';

  @override
  String get workoutTypeStrengthDescription =>
      'Maximalkraft mit schweren Lasten und voller Erholung aufbauen';

  @override
  String get workoutTypeSupersets => 'Supersätze';

  @override
  String get workoutTypeSupersetsDescription =>
      'Gegenüberliegende Muskeln direkt nacheinander für zeiteffizientes Training';

  @override
  String get workoutTypeCircuit => 'Zirkel';

  @override
  String get workoutTypeCircuitDescription =>
      'Wechseln Sie zwischen Stationen mit minimaler Pause für Konditionierung';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Jede Minute: Wiederholungen abschließen und bis zur nächsten Minute ruhen';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'So viele Runden wie möglich innerhalb des Zeitlimits';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Hochintensive Intervalle mit kurzer Erholung abwechseln';

  @override
  String get workoutTypeForTime => 'For Time';

  @override
  String get workoutTypeForTimeDescription =>
      'Das Training so schnell wie möglich abschließen';

  @override
  String get workoutTypeEndurance => 'Ausdauer';

  @override
  String get workoutTypeEnduranceDescription =>
      'Anhaltende Anstrengung bei moderater Intensität für aerobe Kapazität';

  @override
  String get workoutTypeMobility => 'Mobilität';

  @override
  String get workoutTypeMobilityDescription =>
      'Bewegungsumfang und Gelenkgesundheit verbessern';

  @override
  String get methodologyOptional => 'Methodik (optional)';

  @override
  String get trainingTypeOptional => 'Trainingsart (optional)';

  @override
  String get trainingTypeAuto => 'Auto';

  @override
  String get trainingTypeFreeWeights => 'Freie Gewichte';

  @override
  String get trainingTypeMachinesCables => 'Maschinen und Kabel';

  @override
  String get trainingTypeBodyweight => 'Körpergewicht';

  @override
  String get trainingTypeBands => 'Widerstandsbänder';

  @override
  String get trainingTypeSpecial => 'Sonstiges / Speziell';

  @override
  String get methodologyAuto => 'Auto';

  @override
  String get goalsOptional => 'Ziele (optional)';

  @override
  String get musclesOptional => 'Muskeln (optional)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Erweitert';

  @override
  String get failedToUpdateProfile => 'Profil konnte nicht aktualisiert werden';

  @override
  String get activity => 'Aktivität';

  @override
  String get noTrainingsYet => 'Noch keine Trainings';

  @override
  String get generateFirstTraining =>
      'Erstelle dein erstes Training von Startseite';

  @override
  String get noTrainingAvailable => 'Kein Training. Erstelle eines.';

  @override
  String get availableTrainings => 'Verfügbare Trainings';

  @override
  String get pastTrainings => 'Vergangene Trainings';

  @override
  String get stale => 'Veraltet';

  @override
  String get today => 'Heute';

  @override
  String get yesterday => 'Gestern';

  @override
  String daysAgo(int count) {
    return 'vor ${count}T';
  }

  @override
  String get available => 'Verfügbar';

  @override
  String get completed => 'Abgeschlossen';

  @override
  String get completedSingular => 'Abgeschlossen';

  @override
  String get noPastTrainings => 'Noch keine abgeschlossenen Trainings';

  @override
  String get copied => 'Kopiert';

  @override
  String durationMin(int minutes) {
    return '$minutes Min';
  }

  @override
  String durationHr(int hours) {
    return '$hours Std';
  }

  @override
  String durationHrMin(int hours, int minutes) {
    return '$hours Std $minutes Min';
  }

  @override
  String get failedToLoadTrainings => 'Trainings konnten nicht geladen werden';

  @override
  String get startTraining => 'Training Starten';

  @override
  String get cloneTraining => 'Training Klonen';

  @override
  String get addPartner => 'Partner Hinzufügen';

  @override
  String get shareWithUser => 'Mit Benutzer Teilen';

  @override
  String get deleteTraining => 'Training Löschen';

  @override
  String get leaveTraining => 'Training Verlassen';

  @override
  String get reportIssue => 'Problem melden';

  @override
  String deleteTrainingConfirmation(String name) {
    return '\"$name\" löschen? Nicht rückgängig zu machen.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return '\"$name\" verlassen? Nicht mehr sichtbar.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return '$userName als Partner zu \"$trainingName\" hinzufügen?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return '\"$name\" in deine Trainings klonen?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return '\"$trainingName\" mit $userName teilen?';
  }

  @override
  String get trainingDeletedSuccessfully => 'Training erfolgreich gelöscht';

  @override
  String get failedToDeleteTraining => 'Training konnte nicht gelöscht werden';

  @override
  String get leftTrainingSuccessfully => 'Training erfolgreich verlassen';

  @override
  String get partnerAddedSuccessfully => 'Partner erfolgreich hinzugefügt';

  @override
  String get failedToAddPartner => 'Partner konnte nicht hinzugefügt werden';

  @override
  String get trainingSharedSuccessfully => 'Training erfolgreich geteilt';

  @override
  String get failedToShareTraining => 'Training konnte nicht geteilt werden';

  @override
  String get trainingCloned => 'Training geklont';

  @override
  String get failedToCloneTraining => 'Training konnte nicht geklont werden';

  @override
  String get trainingMarkedAsComplete => 'Training abgeschlossen';

  @override
  String get failedToCompleteTraining =>
      'Training konnte nicht abgeschlossen werden';

  @override
  String get feedback => 'Feedback';

  @override
  String get feedbackUpdated => 'Feedback aktualisiert';

  @override
  String get failedToUpdateFeedback =>
      'Feedback konnte nicht aktualisiert werden';

  @override
  String get reportSubmitted => 'Meldung gesendet';

  @override
  String get failedToSubmitReport => 'Meldung konnte nicht gesendet werden';

  @override
  String get shuffleExercise => 'Übung wechseln';

  @override
  String get exerciseShuffled => 'Übung gewechselt';

  @override
  String get failedToShuffleExercise => 'Übung konnte nicht gewechselt werden';

  @override
  String get strategy => 'Strategie';

  @override
  String get typeSelection => 'Typauswahl';

  @override
  String get progression => 'Progression';

  @override
  String get constraints => 'Einschränkungen';

  @override
  String get researchApplied => 'Angewandte Forschung';

  @override
  String get targetMuscles => 'Zielmuskeln';

  @override
  String get naming => 'Benennung';

  @override
  String get trainingRoutines => 'Training';

  @override
  String get noEquipment => 'Keine Ausrüstung';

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
    return '${seconds}s Pause';
  }

  @override
  String repsCount(int count) {
    return '$count Wiederholungen';
  }

  @override
  String weightKgValue(double value) {
    return '$value kg';
  }

  @override
  String get markAsComplete => 'Als Abgeschlossen Markieren';

  @override
  String get updateFeedback => 'Feedback Aktualisieren';

  @override
  String get references => 'Referenzen';

  @override
  String get literature => 'Literatur';

  @override
  String get request => 'Anfrage';

  @override
  String get describeIssue => 'Beschreibe das Problem...';

  @override
  String get submit => 'Absenden';

  @override
  String get close => 'Schließen';

  @override
  String get add => 'Hinzufügen';

  @override
  String get update => 'Aktualisieren';

  @override
  String get clone => 'Klonen';

  @override
  String get copySummary => 'Zusammenfassung kopieren';

  @override
  String get summaryCopied => 'Zusammenfassung in Zwischenablage kopiert';

  @override
  String get routineWarmup => 'Warmup';

  @override
  String get routineWork => 'Arbeit';

  @override
  String get routineCooldown => 'Cooldown';

  @override
  String get share => 'Teilen';

  @override
  String get leave => 'Verlassen';

  @override
  String get tapToStart => 'Tippe zum Starten';

  @override
  String get tapWhenDone => 'Tippe wenn fertig';

  @override
  String get trainingCompleted => 'Training Abgeschlossen!';

  @override
  String greatJobCompleting(String name) {
    return 'Tolle Arbeit bei $name';
  }

  @override
  String get done => 'Fertig';

  @override
  String get complete => 'Abschließen';

  @override
  String routineCounter(int current, int total) {
    return 'Routine $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Block $current/$total';
  }

  @override
  String get exitTraining => 'Training Verlassen?';

  @override
  String get whatWouldYouLikeToDo => 'Was nun?';

  @override
  String get exit => 'Verlassen';

  @override
  String get continueTraining => 'Fortfahren';

  @override
  String get stop => 'Stopp';

  @override
  String get stopTraining => 'Training Stoppen?';

  @override
  String get stopTrainingConfirm => 'Der Timer-Fortschritt geht verloren.';

  @override
  String get failedToMarkComplete =>
      'Training konnte nicht abgeschlossen werden';

  @override
  String get durationMinutes => 'Dauer (Minuten)';

  @override
  String get bodyweight => 'Körpergewicht';

  @override
  String get gym => 'Fitnessstudio';

  @override
  String get custom => 'Sonstiges';

  @override
  String get noEquipmentBodyweightOnly => 'Nur Körpergewicht';

  @override
  String get noGymsDefinedCreateOne =>
      'Kein Fitnessstudio. Erstelle eines im Profil.';

  @override
  String get selectAGym => 'Fitnessstudio auswählen';

  @override
  String get addEquipment => 'Ausrüstung Hinzufügen';

  @override
  String get addEquipmentAvailable => 'Füge deine Ausrüstung hinzu';

  @override
  String get includeWarmupCooldown => 'Aufwärmen und Abkühlen einschließen';

  @override
  String get equipmentPlaceholder => 'z.B. Langhantel, Kurzhanteln';

  @override
  String get customPromptOptional => 'Benutzerdefinierter Prompt (optional)';

  @override
  String get defaultPrompt => 'Standard-Prompt';

  @override
  String get defaultPromptHint =>
      'Ständige Vorgaben für jedes generierte Training, z. B. Sprünge mit hoher Belastung vermeiden';

  @override
  String get useDefaultPrompt => 'Profil-Prompt verwenden';

  @override
  String get noProfilePromptSet =>
      'Kein Profil-Prompt festgelegt. Füge einen in deinem Profil hinzu, um dies zu aktivieren.';

  @override
  String get focusOnUpperBody => 'z.B. Fokus auf Oberkörper';

  @override
  String get trainingPartnersOptional => 'Partner';

  @override
  String get generatingTraining => 'Dein Training wird erstellt...';

  @override
  String get thisMayTakeAMoment => 'Dies kann einen Moment dauern';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Generierung fehlgeschlagen, Versuch #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully => 'Training erfolgreich erstellt!';

  @override
  String get failedToGenerateTraining =>
      'Training konnte nicht erstellt werden';

  @override
  String get generationAlreadyInProgress =>
      'Ein Training wird bereits generiert. Bitte warte, bis es fertig ist.';

  @override
  String get stillGenerating => 'Dein Training wird noch erstellt...';

  @override
  String get generate => 'Erstellen';

  @override
  String get generationStepAnalyzeRecovery =>
      'Erholungsdaten werden analysiert...';

  @override
  String get generationStepReviewHistory =>
      'Trainingshistorie wird überprüft...';

  @override
  String get generationStepCheckConstraints =>
      'Einschränkungen werden geprüft...';

  @override
  String get generationStepPickType => 'Trainingstyp wird gewählt...';

  @override
  String get generationStepPickStrategy => 'Strategie wird gewählt...';

  @override
  String get generationStepSelectExercises => 'Übungen werden ausgewählt...';

  @override
  String get generationStepProgramLoad =>
      'Sätze und Wiederholungen werden programmiert...';

  @override
  String get generationStepWriteCopy => 'Trainingsdetails werden erstellt...';

  @override
  String get generationStepStructure => 'Finalisierung...';

  @override
  String get generationStepDeriveParams => 'Session wird geplant...';

  @override
  String get generationStepTargetMuscles => 'Zielmuskeln werden bestimmt...';

  @override
  String get editGym => 'Fitnessstudio Bearbeiten';

  @override
  String get gymName => 'Name des Fitnessstudios';

  @override
  String get gymNamePlaceholder => 'z.B. Home Gym, McFit';

  @override
  String get availableWeights => 'Verfügbare Gewichte';

  @override
  String get availableWeightsHint =>
      'Gewichtsoptionen für gewichtete Modifikatoren in diesem Fitnessstudio konfigurieren.';

  @override
  String get noEquipmentAddedYet => 'Noch keine Ausrüstung hinzugefügt';

  @override
  String get pleaseEnterGymName => 'Bitte gib den Namen des Fitnessstudios ein';

  @override
  String get addAllEquipment => 'Alle Hinzufügen';

  @override
  String get failedToLoadEquipment => 'Ausrüstung konnte nicht geladen werden';

  @override
  String get selectUser => 'Benutzer Auswählen';

  @override
  String get searchByName => 'Nach Name suchen';

  @override
  String get noUsersAvailable => 'Keine Benutzer verfügbar';

  @override
  String get noMatchingUsers => 'Keine passenden Benutzer';

  @override
  String get noMatchingEquipment => 'Keine passende Ausrüstung';

  @override
  String get instructions => 'Anleitung';

  @override
  String get howWasYourTraining => 'Wie war dein Training?';

  @override
  String get anyAdditionalComments => 'Weitere Kommentare?';

  @override
  String get actualDuration => 'Tatsächliche Dauer (Min)';

  @override
  String get performedValues => 'Tatsächliche Werte';

  @override
  String get notPerformed => 'Nicht ausgeführt';

  @override
  String get repsLabel => 'Wiederholungen';

  @override
  String get durationSecondsLabel => 'Dauer (s)';

  @override
  String get impossible => 'Unmöglich';

  @override
  String get tooHard => 'Zu schwer';

  @override
  String get ok => 'OK';

  @override
  String get easy => 'Leicht';

  @override
  String get tooEasy => 'Zu leicht';

  @override
  String get flag => 'Markieren';

  @override
  String get profile => 'Profil';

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
    return 'Nächste: $name';
  }

  @override
  String get rest => 'Pause';

  @override
  String get upcoming => 'Kommend';

  @override
  String get yourProgress => 'Dein Fortschritt';

  @override
  String trainingsCompleted(int count) {
    return '$count Trainings abgeschlossen';
  }

  @override
  String get completedTrainings => 'abgeschlossene Trainings';

  @override
  String get partneredTrainings => 'Partner-Trainings';

  @override
  String get muscleActivity => 'Muskelaktivität';

  @override
  String get failedToLoadProgress => 'Fortschritt konnte nicht geladen werden';

  @override
  String get noProgressYet =>
      'Schließe Trainings ab, um deinen Fortschritt zu sehen';

  @override
  String get calibration => 'Kalibrierung';

  @override
  String get calibrationAutoOnlyHint =>
      'Während der Kalibrierung ist nur die automatische Trainingsgenerierung verfügbar — du kannst weiterhin einen Partner hinzufügen, die Dauer ändern oder Fitnessstudio und Ausrüstung wählen';

  @override
  String get calibrationGlobal => 'Gesamt';

  @override
  String get calibrationNeeded =>
      'Absolviere dein erstes Training, damit Vigor die Empfehlungen auf dein Level abstimmen kann';

  @override
  String get calibrationDescription =>
      'Während der Kalibrierung sammelt die Plattform Daten aus deinem Feedback, um eine erste Einschätzung deines Fitnesszustands und Levels zu machen';

  @override
  String get calibrationInProgress =>
      'Deine Trainings werden mit jeder Einheit intelligenter';

  @override
  String get calibrationTrainingNote =>
      'Dieses Training stimmt möglicherweise nicht vollständig mit deinen Zielen überein — das System lernt noch dein Fitnesslevel und priorisiert Bewegungsvielfalt, um ein vollständiges Profil aufzubauen';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total Muskelgruppen kalibriert';
  }

  @override
  String get capabilities => 'Fähigkeiten';

  @override
  String get muscleHeatMap => 'Muskel-Heatmap';

  @override
  String get heatResting => 'Ruhend';

  @override
  String get heatRecovered => 'Erholt';

  @override
  String get heatActive => 'Aktiv';

  @override
  String get heatWarm => 'Warm';

  @override
  String get heatHot => 'Intensiv';

  @override
  String get noTrainingsCompletedYet =>
      'Starte ein Training um hier etwas zu sehen';

  @override
  String get theme => 'Thema';

  @override
  String get themeAuto => 'Auto';

  @override
  String get themeLight => 'Hell';

  @override
  String get themeDark => 'Dunkel';

  @override
  String get themeAutoDescription => 'Systemeinstellungen folgen';

  @override
  String get appearance => 'Erscheinungsbild';

  @override
  String get trainingDefaults => 'Standardwerte';

  @override
  String get defaultDuration => 'Trainingsdauer';

  @override
  String get warmupCooldown => 'Aufwärmen und Abkühlen';

  @override
  String get timer => 'Timer';

  @override
  String get intervalJingle => 'Pfeife bei Intervallwechsel';

  @override
  String get duckOtherAudio => 'Andere Audiowiedergabe leiser';

  @override
  String get duckOtherAudioDescription =>
      'Reduziert die Lautstärke von Musik und anderen Apps während des Pfiffs';

  @override
  String get liveTimerNotification => 'Live-Timer-Benachrichtigung';

  @override
  String get liveTimerNotificationDescription =>
      'Zeigt die verstrichene Zeit und Steuerungen in der Statusleiste während des Trainings an';

  @override
  String get goalHypertrophy => 'Muskelaufbau';

  @override
  String get goalHypertrophyDescription =>
      'Baue Muskelmasse mit gezieltem Krafttraining auf';

  @override
  String get goalFatLoss => 'Fettabbau';

  @override
  String get goalFatLossDescription =>
      'Verbrenne Kalorien und reduziere Körperfett mit intensiven Workouts';

  @override
  String get goalToning => 'Straffung';

  @override
  String get goalToningDescription =>
      'Entwickle definierte Muskeln und ein athletisches Erscheinungsbild';

  @override
  String get goalPosture => 'Haltung';

  @override
  String get goalPostureDescription =>
      'Stärke Rücken und Core für bessere Ausrichtung';

  @override
  String get goalRehabilitation => 'Rehabilitation';

  @override
  String get goalRehabilitationDescription =>
      'Sichere, kontrollierte Übungen zur Verletzungserholung';

  @override
  String get goalWellness => 'Wohlbefinden';

  @override
  String get goalWellnessDescription =>
      'Ausgewogene Workouts für Gesundheit und Stressabbau';

  @override
  String get goalFlexibility => 'Flexibilität';

  @override
  String get goalFlexibilityDescription =>
      'Verbessere die Beweglichkeit mit Dehnung und Mobilität';

  @override
  String get goalSports => 'Sportliche Leistung';

  @override
  String get goalSportsDescription =>
      'Steigere die athletische Fähigkeit mit Kraft- und Agilitätstraining';

  @override
  String get lastSevenDays => 'Letzte 7 Tage';

  @override
  String get trainingPlan => 'Trainingsplan';

  @override
  String get sessionsPerWeek => 'Einheiten pro Woche';

  @override
  String get sessionDuration => 'Einheitsdauer';

  @override
  String get preferredTime => 'Bevorzugte Zeit';

  @override
  String get recommendedTime => 'Empfohlene Zeit';

  @override
  String get methodologyMix => 'Methodenmix';

  @override
  String get pastWeeks => 'Vergangene Wochen';

  @override
  String get weeklyTarget => 'Wochenziel';

  @override
  String daysLeft(int count) {
    return '$count Tage übrig';
  }

  @override
  String get recommended => 'Empfohlen';

  @override
  String get duration => 'Dauer';

  @override
  String get familyHorizontalPush => 'Drücken';

  @override
  String get familyHorizontalPull => 'Ziehen';

  @override
  String get familyVerticalPush => 'Überkopf';

  @override
  String get familyVerticalPull => 'Klimmzug';

  @override
  String get familySquat => 'Kniebeuge';

  @override
  String get familyHinge => 'Hüftbeugung';

  @override
  String get familyCore => 'Core';

  @override
  String get familyCarry => 'Tragen';

  @override
  String get familyCardio => 'Cardio';

  @override
  String get familyMobility => 'Mobilität';

  @override
  String get familyBalance => 'Gleichgewicht';

  @override
  String get trainingQuality => 'Wie hat dir das Training gefallen?';

  @override
  String get trainingQualityHint =>
      'Hilft uns, die Qualität des generierten Trainings zu bewerten';

  @override
  String get qualityReasonHint => 'Was könnte verbessert werden?';

  @override
  String get good => 'Gut';

  @override
  String get bad => 'Schlecht';

  @override
  String get loadingMsg1 => 'Analyse deines Profils...';

  @override
  String get loadingMsg2 => 'Übungen auswählen...';

  @override
  String get loadingMsg3 => 'Routine wird erstellt...';

  @override
  String get loadingMsg4 => 'Trainingsvolumen berechnen...';

  @override
  String get loadingMsg5 => 'Pausenzeiten optimieren...';

  @override
  String get loadingMsg6 => 'Studien abgleichen...';

  @override
  String get loadingMsg7 => 'Muskelgruppen ausbalancieren...';

  @override
  String get loadingMsg8 => 'Progressionspfad erstellen...';

  @override
  String get loadingMsg9 => 'Intensität feinabstimmen...';

  @override
  String get loadingMsg10 => 'Bewegungsmuster prüfen...';

  @override
  String get loadingMsg11 => 'Erholungsbedarf einschätzen...';

  @override
  String get loadingMsg12 => 'Übungsvarianten auswählen...';

  @override
  String get loadingMsg13 => 'Trainingsblöcke strukturieren...';

  @override
  String get loadingMsg14 => 'Arbeitsintervalle festlegen...';

  @override
  String get loadingMsg15 => 'Sportwissenschaft anwenden...';

  @override
  String get loadingMsg16 => 'Aufwärmphase gestalten...';

  @override
  String get loadingMsg18 => 'Lastverteilung bewerten...';

  @override
  String get loadingMsg19 => 'Deine Session personalisieren...';

  @override
  String get loadingMsg20 => 'Fast fertig...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Optimierung für $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Anpassung an deine Verletzungen...';

  @override
  String get loadingMsgFavorites => 'Deine Lieblingsübungen priorisieren...';

  @override
  String get loadingMsgConditions => 'Anpassung an deine Bedingungen...';

  @override
  String loadingMsgMethodology(String methodology) {
    return '$methodology-Session gestalten...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Training mit $type...';
  }

  @override
  String get loadingMsgPartners => 'Partnertraining koordinieren...';

  @override
  String loadingMsgGym(String gym) {
    return '$gym-Geräte laden...';
  }

  @override
  String get loadingMsgHistory => 'Letzte Trainings analysieren...';

  @override
  String get loadingRetryMsg1 => 'hmm, das war nicht ganz richtig — nochmal';

  @override
  String get loadingRetryMsg2 => 'ich versuch\'s nochmal...';

  @override
  String get loadingRetryMsg3 => 'nicht ganz — noch ein Versuch';

  @override
  String get loadingRetryMsg4 => 'noch ein Versuch, Moment';

  @override
  String get loadingRetryMsg5 => 'oops, wird neu kalibriert...';

  @override
  String get loadingRetryMsg6 => 'fast gehabt — nochmal';

  @override
  String nSelected(int count) {
    return '$count ausgewählt';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return '$count Trainings löschen?';
  }

  @override
  String get trainingsDeletedSuccessfully => 'Trainings erfolgreich gelöscht';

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
  String get pendingFeedbacks => 'Ausstehende Feedbacks';

  @override
  String get pendingFeedbacksDescription =>
      'Einige deiner Trainings sind als abgeschlossen markiert, aber du hast noch kein Feedback gegeben. Feedback hilft, deine zukünftigen Trainingsempfehlungen zu verbessern.';

  @override
  String get equipmentPartner => 'Trainingspartner';

  @override
  String get equipmentBalanceBoard => 'Balance Board';

  @override
  String get equipmentBand => 'Gummiband';

  @override
  String get equipmentBarbell => 'Langhantel';

  @override
  String get equipmentBench => 'Hantelbank';

  @override
  String get equipmentBox => 'Sprungbox';

  @override
  String get equipmentBosuBall => 'Bosu Ball';

  @override
  String get equipmentCable => 'Kabelzug';

  @override
  String get equipmentDipStation => 'Dipstation';

  @override
  String get equipmentDumbbell => 'Kurzhantel';

  @override
  String get equipmentEllipticalMachine => 'Crosstrainer';

  @override
  String get equipmentEzBarbell => 'EZ-Stange';

  @override
  String get equipmentHammer => 'Vorschlaghammer';

  @override
  String get equipmentKettlebell => 'Kettlebell';

  @override
  String get equipmentMedicineBall => 'Medizinball';

  @override
  String get equipmentOlympicBarbell => 'Olympische Langhantel';

  @override
  String get equipmentPullUpBar => 'Klimmzugstange';

  @override
  String get equipmentResistanceBand => 'Widerstandsband';

  @override
  String get equipmentRings => 'Turnringe';

  @override
  String get equipmentRoller => 'Faszienrolle';

  @override
  String get equipmentRope => 'Seil';

  @override
  String get equipmentRowingMachine => 'Rudergerät';

  @override
  String get equipmentSkiergMachine => 'Skiergometer';

  @override
  String get equipmentSmithMachine => 'Multipresse';

  @override
  String get equipmentStabilityBall => 'Gymnastikball';

  @override
  String get equipmentStationaryBike => 'Heimtrainer';

  @override
  String get equipmentStepmillMachine => 'Treppensteiger';

  @override
  String get equipmentTire => 'Reifen';

  @override
  String get equipmentTreadmill => 'Laufband';

  @override
  String get equipmentTrapBar => 'Trap Bar';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Armergometer';

  @override
  String get equipmentWheelRoller => 'Bauchroller';

  @override
  String get muscleChest => 'Brust';

  @override
  String get muscleBack => 'Rücken';

  @override
  String get muscleShoulders => 'Schultern';

  @override
  String get muscleArms => 'Arme';

  @override
  String get muscleCore => 'Core';

  @override
  String get muscleGlutes => 'Gesäß';

  @override
  String get muscleLegs => 'Beine';

  @override
  String get modifierWeightedVest => 'Gewichtsweste';

  @override
  String get modifierParallettes => 'Mini-Barren';

  @override
  String get modifierAnkleWeights => 'Fußgewichte';

  @override
  String get modifierDipBelt => 'Dip-Gürtel';

  @override
  String get modifierPushUpBars => 'Liegestützgriffe';

  @override
  String get modifierResistanceBands => 'Widerstandsbänder';

  @override
  String get modifierWeight => 'Gewicht';

  @override
  String get modifierWristWeights => 'Handgelenkgewichte';

  @override
  String get healthData => 'Gesundheitsdaten';

  @override
  String get healthConnected => 'Verbunden';

  @override
  String get healthSynchronizing => 'Synchronisierung...';

  @override
  String get healthSynchronized => 'Synchronisiert';

  @override
  String get healthSynchronize => 'Jetzt synchronisieren';

  @override
  String get healthNotConnected => 'Nicht verbunden';

  @override
  String get healthNativeOnly => 'Verfügbar auf iOS und Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Erstelle deine persönlichen Referenzwerte ($days/14 Tage)';
  }

  @override
  String get healthSyncNoData =>
      'Keine Gesundheitsdaten auf dem Gerät gefunden';

  @override
  String get healthSyncFailed => 'Sync failed';

  @override
  String healthSyncFailedDetail(String error) {
    return 'Data read from device but upload failed: $error';
  }

  @override
  String get healthSyncTypeFull => 'Vollständig';

  @override
  String get healthSyncTypeIncremental => 'Inkrementell';

  @override
  String healthSourceData(int metrics, int sessions) {
    return '$metrics Metriken · $sessions Sitzungen';
  }

  @override
  String get healthBackend => 'Backend';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days Tage · $sessions Sitzungen';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Trennen & Daten löschen';

  @override
  String get healthDisconnectConfirmation =>
      'Gesundheitsdaten trennen? Alle synchronisierten Daten werden gelöscht. Dies kann nicht rückgängig gemacht werden.';

  @override
  String get healthDisconnectedSuccessfully => 'Gesundheitsdaten getrennt';

  @override
  String get failedToDisconnectHealth =>
      'Gesundheitsdaten konnten nicht getrennt werden';

  @override
  String get healthConnect => 'Verbinden';

  @override
  String get healthMetrics => 'Gesundheitsdaten';

  @override
  String get healthAdjustment => 'Gesundheitsanpassung';

  @override
  String get healthPermissionsTitle => 'Wearable verbinden';

  @override
  String get healthPermissionsDescription =>
      'Vigor liest deine Gesundheitsdaten, um dein Training zu personalisieren. Bessere Schlaf-, Erholungs- und Aktivitätsdaten bedeuten intelligentere Trainingsempfehlungen.';

  @override
  String get healthPermissionsReadOnly =>
      'Größe & Gewicht mit Gesundheit synchronisiert';

  @override
  String get healthPermissionsSleep => 'Schlafdauer und -phasen';

  @override
  String get healthPermissionsHrv => 'Herzfrequenzvariabilität (HRV)';

  @override
  String get healthPermissionsRhr => 'Ruheherzfrequenz';

  @override
  String get healthPermissionsSteps => 'Tägliche Schritte';

  @override
  String get healthPermissionsWorkouts => 'Trainingseinheiten und Herzfrequenz';

  @override
  String get healthPermissionsGrant => 'Gesundheitsdaten verbinden';

  @override
  String get healthPermissionsSkip => 'Jetzt nicht';

  @override
  String get healthPermissionsGranted => 'Gesundheitsdaten verbunden';

  @override
  String get healthPermissionsDenied => 'Berechtigungen wurden nicht erteilt';

  @override
  String get healthOnboardingTitle => 'Wearable verbinden';

  @override
  String get healthOnboardingDescription =>
      'Verbinde deine Gesundheitsdaten und Vigor passt dein Training an Schlaf, Erholung und Bewegung an.';

  @override
  String get healthOnboardingConnect => 'Verbinden';

  @override
  String get healthOnboardingDismiss => 'Vielleicht später';

  @override
  String get readinessTitle => 'Tagesform';

  @override
  String get readinessGreen => 'Trainiere heute!';

  @override
  String get readinessYellow => 'Heute nur locker';

  @override
  String get readinessRed => 'Ruh dich aus, du bist platt';

  @override
  String get readinessWellDone => 'Gut gemacht heute!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Gut gemacht: Dein Training für heute ist schon erledigt und die Erholung sieht gut aus.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Gut gemacht: Dein Training für heute ist schon erledigt. Die Erholung ist noch nicht vollständig.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Gut gemacht: Dein Training für heute ist schon erledigt. Die Erholung ist niedrig, ruh dich jetzt aus.';

  @override
  String get readinessMetricSleep => 'Schlaf';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'Ruhepuls';

  @override
  String get readinessMetricBaseline => 'Referenz';

  @override
  String get readinessMetricAvg7Days => '7-Tage-Mittel';

  @override
  String get readinessMetricLoad => 'Aktuelle Belastung';

  @override
  String get readinessLoadVigor => 'Vigor-Einheiten';

  @override
  String get readinessLoadExternal => 'Externe Aktivitäten';

  @override
  String get readinessLast3Days => 'Letzte 3 Tage';

  @override
  String get readinessLast7Days => 'Letzte 7 Tage';

  @override
  String get readinessSummaryGreen =>
      'Du bist heute trainingsbereit — die Erholung sieht gut aus.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'Du bist heute trainingsbereit, auch wenn $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Heute ruhig angehen: Die Erholung ist nicht vollständig.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Heute ruhig angehen: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Heute besser ruhen: Die Erholung reicht nicht.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Heute besser ruhen: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'der Schlaf war etwas kurz';

  @override
  String get readinessDriverSleepStrong => 'du hast schlecht geschlafen';

  @override
  String get readinessDriverHrvMild =>
      'die Herzfrequenzvariabilität ist etwas niedrig';

  @override
  String get readinessDriverHrvStrong =>
      'die Herzfrequenzvariabilität ist niedrig';

  @override
  String get readinessDriverRhrMild => 'der Ruhepuls ist etwas hoch';

  @override
  String get readinessDriverRhrStrong => 'der Ruhepuls ist hoch';

  @override
  String get readinessDriverLoad => 'die Belastung der letzten Tage war hoch';

  @override
  String get healthInstallHcTitle => 'Health Connect erforderlich';

  @override
  String get healthInstallHcDescription =>
      'Health Connect wird benötigt, um deine Wearable-Daten zu synchronisieren. Installiere es aus dem Play Store.';

  @override
  String get healthInstallHc => 'Health Connect installieren';

  @override
  String get heartRate => 'Herzfrequenz';

  @override
  String get avgHr => 'Ø HF';

  @override
  String get maxHr => 'Max HF';

  @override
  String get bpm => 'bpm';

  @override
  String get hrZones => 'HF-Zonen';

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
  String get healthDailySleep => 'Schlaf';

  @override
  String get healthDailyRestingHr => 'Ruhe-HF';

  @override
  String get healthDailyHrv => 'HRV';

  @override
  String get healthDailySteps => 'Schritte';

  @override
  String get healthDailyCalories => 'Kalorien';

  @override
  String get healthDailyNoData => 'Noch keine Gesundheitsdaten';

  @override
  String get externalWorkout => 'Externes Training';

  @override
  String get exerciseTypeRunning => 'Laufen';

  @override
  String get exerciseTypeWalking => 'Gehen';

  @override
  String get exerciseTypeBiking => 'Radfahren';

  @override
  String get exerciseTypeYoga => 'Yoga';

  @override
  String get exerciseTypeSwimming => 'Schwimmen';

  @override
  String get exerciseTypeHiking => 'Wandern';

  @override
  String get exerciseTypeStrengthTraining => 'Krafttraining';

  @override
  String get exerciseTypeFunctionalStrengthTraining => 'Funktionelles Training';

  @override
  String get exerciseTypeTraditionalStrengthTraining => 'Krafttraining';

  @override
  String get exerciseTypeRunningTreadmill => 'Laufband';

  @override
  String get exerciseTypeBikingStationary => 'Ergometer';

  @override
  String get exerciseTypeWalkingTreadmill => 'Laufband gehen';

  @override
  String get exerciseTypeRowing => 'Rudern';

  @override
  String get exerciseTypePilates => 'Pilates';

  @override
  String get exerciseTypeDancing => 'Tanzen';

  @override
  String get exerciseTypeElliptical => 'Crosstrainer';

  @override
  String get exerciseTypeStairClimbing => 'Treppensteigen';

  @override
  String get exerciseTypeOther => 'Training';

  @override
  String get appLogs => 'App-Protokolle';

  @override
  String get viewLogs => 'Protokolle anzeigen';

  @override
  String get exportLogs => 'Protokolle exportieren';

  @override
  String get clearLogs => 'Protokolle löschen';

  @override
  String get noLogsYet => 'Noch keine Protokolle vorhanden';

  @override
  String get logsCleared => 'Protokolle gelöscht';

  @override
  String logEntries(int count) {
    return '$count Protokolleinträge';
  }

  @override
  String get generateSession => 'Sitzung Erstellen';

  @override
  String get flowSession => 'Flow-Sitzung';

  @override
  String get flowSessionDescription =>
      'Yoga, Dehnung und Mobilität für Erholung und Wohlbefinden';

  @override
  String get loadingMsgFlow1 => 'Kürzlich trainierte Muskeln erfassen...';

  @override
  String get loadingMsgFlow2 => 'Deinen Erholungsflow gestalten...';

  @override
  String get loadingMsgFlow3 => 'Haltungen für deine Mobilität auswählen...';

  @override
  String get loadingMsgFlow4 => 'Verletzungssichere Bewegungen prüfen...';

  @override
  String get loadingMsgFlow5 =>
      'Deine achtsame Bewegungssequenz zusammenstellen...';

  @override
  String get noFlowSessionsYet => 'Noch keine Flow-Sitzungen';

  @override
  String get generateFirstFlow =>
      'Erstelle deine erste Flow-Sitzung, um mit Erholung und Dehnung zu beginnen.';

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
  String get trajectory => 'Verlauf';

  @override
  String get refine => 'Verfeinern';

  @override
  String get refineDescription =>
      'Beschreibe, was sich ändern soll. Alles andere bleibt unverändert.';

  @override
  String get refinePromptHint =>
      'z. B. Kniebeugen durch Klimmzüge ersetzen, kürzer machen';

  @override
  String get aiUnavailableDuringCalibration =>
      'Noch nicht verfügbar – KI-Funktionen werden nach Abschluss der Kalibrierung freigeschaltet';

  @override
  String get failedToRefineTraining =>
      'Training konnte nicht verfeinert werden';

  @override
  String get stack => 'Stapel';

  @override
  String get parentTraining => 'Übergeordnetes Training';

  @override
  String get childTraining => 'Untergeordnetes Training';

  @override
  String get gymPrompt => 'Gym-Prompt';

  @override
  String get gymPromptHint =>
      'Ständige Vorgaben für dieses Gym, z. B. mit 5 Minuten Laufband beginnen';

  @override
  String get useGymPrompt => 'Gym-Prompt verwenden';

  @override
  String get muscleChallengeTitle => 'Wie stark wurde jeder Muskel gefordert?';

  @override
  String get muscleChallengeBarely => 'Kaum';

  @override
  String get muscleChallengeRight => 'Genau richtig';

  @override
  String get muscleChallengeLimit => 'Am Limit';

  @override
  String get jointPainTitle => 'Hat etwas wehgetan?';

  @override
  String get stillSoreTitle => 'Noch Muskelkater von der letzten Einheit?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Abschlussprüfung nicht bestanden: $reason. Neustart ab $node (Versuch $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'ein signalisiertes Risiko wird im Programm nicht abgemildert';

  @override
  String get finalizationReasonAdherence =>
      'ein ausdrückliches Element deiner Anfrage fehlt oder wird widersprochen';

  @override
  String get finalizationReasonCopyTruth =>
      'die Beschreibung behauptet etwas, das das Programm nicht enthält';

  @override
  String get finalizationReasonCoherence =>
      'die Sitzungsstruktur ist inkohärent';

  @override
  String get finalizationReasonGate =>
      'das Programm verletzt eine harte Vorgabe (Gerät, Ausschluss oder Kontraindikation)';

  @override
  String get generationNodeDeriveParams => 'Anfrageplanung';

  @override
  String get generationNodeAnalyzeRecovery => 'Erholungsanalyse';

  @override
  String get generationNodeReviewHistory => 'Verlaufsprüfung';

  @override
  String get generationNodeCheckConstraints => 'Vorgabenprüfung';

  @override
  String get generationNodePickType => 'Typwahl';

  @override
  String get generationNodePickStrategy => 'Strategiewahl';

  @override
  String get generationNodeTargetMuscles => 'Muskelzielwahl';

  @override
  String get generationNodeSelectExercises => 'Übungsauswahl';

  @override
  String get generationNodeProgramLoad => 'Lastplanung';

  @override
  String get generationNodeWriteCopy => 'Sitzungsbeschreibung';

  @override
  String get sessionModeMobility => 'Mobilität';

  @override
  String get signInWithEmail => 'Mit E-Mail anmelden';

  @override
  String get createAccount => 'Konto erstellen';

  @override
  String get haveAuthLink => 'Ich habe einen Link aus einer E-Mail';

  @override
  String get emailLabel => 'E-Mail';

  @override
  String get passwordLabel => 'Passwort';

  @override
  String get confirmPasswordLabel => 'Passwort bestätigen';

  @override
  String get currentPasswordLabel => 'Aktuelles Passwort';

  @override
  String get newPasswordLabel => 'Neues Passwort';

  @override
  String get signInAction => 'Anmelden';

  @override
  String get forgotPassword => 'Passwort vergessen?';

  @override
  String get invalidCredentials => 'E-Mail oder Passwort nicht erkannt.';

  @override
  String get passwordLengthRule => '12 bis 128 Zeichen verwenden.';

  @override
  String get passwordMismatch => 'Passwörter stimmen nicht überein.';

  @override
  String get passwordEqualsEmail =>
      'Das Passwort muss sich vom E-Mail-Namen unterscheiden.';

  @override
  String get invalidEmail => 'Gültige E-Mail-Adresse eingeben.';

  @override
  String get checkMailTitle => 'E-Mail prüfen';

  @override
  String get checkMailBody =>
      'Wenn die Adresse E-Mails empfangen kann, ist eine Nachricht unterwegs. Öffnen Sie den Link darin.';

  @override
  String get resendEmail => 'Erneut senden';

  @override
  String get resendSent => 'Anfrage gesendet. Bitte einige Minuten warten.';

  @override
  String get resetPasswordTitle => 'Passwort zurücksetzen';

  @override
  String get sendResetLink => 'Link zum Zurücksetzen senden';

  @override
  String get backToSignIn => 'Zurück zur Anmeldung';

  @override
  String get verifyEmailTitle => 'E-Mail bestätigen';

  @override
  String get verifyEmailBody =>
      'Tippen Sie auf die Schaltfläche, um die Adresse zu bestätigen und das Konto fertig zu erstellen.';

  @override
  String get verifyEmailAction => 'E-Mail bestätigen';

  @override
  String get verifyEmailDone => 'E-Mail bestätigt. Bitte anmelden.';

  @override
  String get alreadyRegisteredNotice =>
      'Diese Adresse hat bereits ein Konto. Bitte anmelden.';

  @override
  String get resetLinkBody =>
      'Neues Passwort wählen. Alle Sitzungen werden abgemeldet.';

  @override
  String get resetPasswordAction => 'Neues Passwort setzen';

  @override
  String get resetPasswordDone =>
      'Passwort aktualisiert. Mit neuem Passwort anmelden.';

  @override
  String get authLinkInvalid =>
      'Dieser Link ist ungültig oder abgelaufen. Neuen anfordern.';

  @override
  String get pasteLinkTitle => 'Link einfügen';

  @override
  String get pasteLinkHint => 'Link aus der E-Mail';

  @override
  String get pasteLinkAction => 'Link öffnen';

  @override
  String get pasteLinkInvalid =>
      'Das sieht nicht nach einem Vigor-E-Mail-Link aus.';

  @override
  String get showPassword => 'Passwort anzeigen';

  @override
  String get hidePassword => 'Passwort ausblenden';

  @override
  String get accountSection => 'Konto';

  @override
  String get signInMethods => 'Anmeldemethoden';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'E-Mail und Passwort';

  @override
  String get verifiedLabel => 'Bestätigt';

  @override
  String get noPasswordSet => 'Kein Passwort gesetzt';

  @override
  String get passwordSet => 'Passwort gesetzt';

  @override
  String get setPasswordAction => 'Passwort setzen';

  @override
  String get changePasswordAction => 'Passwort ändern';

  @override
  String get linkGoogleAction => 'Google verknüpfen';

  @override
  String get googleLinked => 'Google verknüpft.';

  @override
  String get linkDifferentEmailTitle => 'Andere E-Mail-Adresse';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'Das Google-Konto nutzt $googleEmail, dieses Konto nutzt $accountEmail. Trotzdem verknüpfen?';
  }

  @override
  String get linkGoogleConflict =>
      'Dieses Google-Konto ist mit einem anderen Konto verknüpft.';

  @override
  String get freshSignInRequired =>
      'Bitte erneut anmelden und dann sofort das Passwort setzen.';

  @override
  String get passwordUpdated => 'Passwort aktualisiert.';

  @override
  String get genericAuthError =>
      'Etwas ist schiefgelaufen. Bitte erneut versuchen.';

  @override
  String get registrationsDisabled =>
      'Die Registrierung ist geschlossen. Melde dich mit einem bestehenden Konto an.';

  @override
  String get identitiesLoadError =>
      'Anmeldemethoden konnten nicht geladen werden.';

  @override
  String get retryAction => 'Erneut versuchen';

  @override
  String get linkGoogleConfirmAction => 'Trotzdem verknüpfen';

  @override
  String get overrideValues => 'Tatsächliche Werte bearbeiten';

  @override
  String get revertOverride => 'Zurücksetzen';

  @override
  String get revertAllOverrides => 'Alle zurücksetzen';

  @override
  String get ratingRefersToProposed =>
      'Bewerte die ursprünglich vorgeschlagene Dosis, nicht die ausgeführte.';

  @override
  String proposedDose(String dose) {
    return 'Vorgeschlagen: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Ausgeführt: $dose';
  }

  @override
  String get plansTitle => 'Trainerpläne';

  @override
  String get addPlan => 'Plan hinzufügen';

  @override
  String get noPlansYet => 'Noch keine Trainerpläne';

  @override
  String get planArchived => 'Archiviert';

  @override
  String get planArchive => 'Archivieren';

  @override
  String get planUnarchive => 'Wiederherstellen';

  @override
  String planNextDay(String label) {
    return 'Nächster: $label';
  }

  @override
  String planDaysCount(int count) {
    return '$count Tage';
  }

  @override
  String get planBuilderTitle => 'Neuer Trainerplan';

  @override
  String get planEditTitle => 'Trainerplan bearbeiten';

  @override
  String get planName => 'Planname';

  @override
  String get planNamePlaceholder => 'z. B. Kraftblock A';

  @override
  String get planAddDay => 'Tag hinzufügen';

  @override
  String get planRemoveDay => 'Tag entfernen';

  @override
  String get planDayLabel => 'Tagesbezeichnung';

  @override
  String get planDayLabelPlaceholder => 'z. B. Beine';

  @override
  String get planWorkArea => 'Arbeit';

  @override
  String get planAddWorkSection => 'Arbeitsabschnitt hinzufügen';

  @override
  String get planWorkSectionLabel => 'Abschnittsbezeichnung (optional)';

  @override
  String get planAddBlock => 'Block hinzufügen';

  @override
  String get planBlockRepeats => 'Blockwiederholungen';

  @override
  String get planBlockRestSeconds =>
      'Pause zwischen Wiederholungen (s, optional)';

  @override
  String get planAddExercise => 'Übung hinzufügen';

  @override
  String get planAddAlternative => 'Alternative hinzufügen (ODER)';

  @override
  String get planAlternativeOr => 'oder';

  @override
  String get planRemove => 'Entfernen';

  @override
  String get planWeightOptional => 'Vorgegebenes Gewicht (kg, optional)';

  @override
  String get planRestOptionalSeconds => 'Pause nach der Übung (s, optional)';

  @override
  String get planRecapTitle => 'Planzusammenfassung';

  @override
  String get planRecapEdit => 'Zurück zur Bearbeitung';

  @override
  String get planConfirmSave => 'Bestätigen und speichern';

  @override
  String get planSaved => 'Plan gespeichert';

  @override
  String get planSaveFailed => 'Plan konnte nicht gespeichert werden';

  @override
  String get planValidationName => 'Gib dem Plan einen Namen';

  @override
  String get planValidationDayEmpty =>
      'Jeder Tag braucht mindestens einen Block';

  @override
  String get planValidationBlockEmpty =>
      'Jeder Block braucht mindestens eine Übung';

  @override
  String get planValidationDose =>
      'Lege Wiederholungen oder Dauer für jede Übung fest';

  @override
  String get planRestByVigor => 'Pause von Vigor festgelegt';

  @override
  String get planMode => 'Plan';

  @override
  String get planSelectPlan => 'Trainerplan';

  @override
  String get planNoPlansAvailable =>
      'Keine aktiven Trainerpläne. Erstelle einen in deinem Profil.';

  @override
  String get planSelectDay => 'Tag';

  @override
  String planProposedDay(String label) {
    return 'Vorschlag: $label';
  }

  @override
  String get planPostponeTitle => 'Diesen Plantag verschieben?';

  @override
  String planPostponeMessage(int score) {
    return 'Die Bereitschaft ist niedrig ($score). Der Plantag bleibt in der Warteschlange: Mache heute stattdessen eine individuelle Einheit oder Mobility.';
  }

  @override
  String get planPostponeCustom => 'Individuelle Einheit';

  @override
  String get planPostponeMobility => 'Mobility';

  @override
  String get planDeviationsTitle => 'Planabweichungen';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise ersetzt durch $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise übersprungen';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise getauscht gegen $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Gerät nicht verfügbar';

  @override
  String get planDeviationReasonSafety => 'Sicherheit';

  @override
  String get swapExercise => 'Übung tauschen';

  @override
  String get revertSwap => 'Tausch rückgängig machen';

  @override
  String proposedExercise(String exercise) {
    return 'Vorgeschlagen: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Tausch aus Feedback';

  @override
  String get methodologyPlan => 'Trainerplan';

  @override
  String get planCatalogEmpty => 'Keine Übung entspricht deiner Suche';

  @override
  String get planCatalogLoadFailed =>
      'Übungskatalog konnte nicht geladen werden';

  @override
  String get planEmptyArea => 'Leer';

  @override
  String get planMoveUp => 'Nach oben';

  @override
  String get planMoveDown => 'Nach unten';

  @override
  String get planArchivedSuccessfully => 'Plan archiviert';

  @override
  String get planUnarchivedSuccessfully => 'Plan wiederhergestellt';

  @override
  String get planImport => 'Plan importieren';

  @override
  String get planImportedSuccessfully => 'Plan importiert';

  @override
  String get planImportFailed => 'Plan konnte nicht importiert werden';

  @override
  String get planShareFailed => 'Plan konnte nicht geteilt werden';
}
