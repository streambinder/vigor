// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Italian (`it`).
class AppLocalizationsIt extends AppLocalizations {
  AppLocalizationsIt([String locale = 'it']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Home';

  @override
  String get navActivity => 'Attività';

  @override
  String get navProfile => 'Profilo';

  @override
  String get storageErrorTitle => 'Vigor - Errore di archiviazione';

  @override
  String get storageUnavailable => 'Archiviazione non disponibile';

  @override
  String get storageErrorMessage =>
      'Richiesto archivio sicuro. Controlla le impostazioni.';

  @override
  String get signInWithGoogle => 'Accedi con Google';

  @override
  String get signingIn => 'Accesso in corso...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Inizializzazione di Google Sign In fallita';

  @override
  String signInError(String message) {
    return 'Errore di accesso: $message';
  }

  @override
  String get googleSignInFailed => 'Accesso con Google fallito';

  @override
  String get failedToGetAuthToken =>
      'Impossibile ottenere il token di autenticazione';

  @override
  String errorProcessingSignIn(String message) {
    return 'Errore durante l\'elaborazione dell\'accesso: $message';
  }

  @override
  String get googleSignInInitializing =>
      'Google Sign In è ancora in fase di inizializzazione...';

  @override
  String get readyToTrain => 'Pronto ad allenarti?';

  @override
  String get generateTrainingDescription =>
      'Crea un allenamento su misura per i tuoi obiettivi';

  @override
  String get generateTraining => 'Genera Allenamento';

  @override
  String get refresh => 'Aggiorna';

  @override
  String get logout => 'Esci';

  @override
  String get userDataRefreshed => 'Dati utente aggiornati';

  @override
  String get editProfile => 'Modifica Profilo';

  @override
  String get settings => 'Impostazioni';

  @override
  String get other => 'Altro';

  @override
  String get deleteGym => 'Elimina Palestra';

  @override
  String deleteGymConfirmation(String name) {
    return 'Eliminare \"$name\"?';
  }

  @override
  String get cancel => 'Annulla';

  @override
  String get delete => 'Elimina';

  @override
  String get logoutConfirmation => 'Uscire?';

  @override
  String get deleteAccount => 'Elimina Account';

  @override
  String get deleteAccountConfirmation =>
      'Eliminare l\'account? Non può essere annullato.';

  @override
  String get accountDeletedSuccessfully => 'Account eliminato con successo';

  @override
  String get failedToDeleteAccount => 'Impossibile eliminare l\'account';

  @override
  String get failedToLoadGyms => 'Impossibile caricare le palestre';

  @override
  String get gymAddedSuccessfully => 'Palestra aggiunta con successo';

  @override
  String get failedToAddGym => 'Impossibile aggiungere la palestra';

  @override
  String get gymUpdatedSuccessfully => 'Palestra aggiornata con successo';

  @override
  String get failedToUpdateGym => 'Impossibile aggiornare la palestra';

  @override
  String get gymDeletedSuccessfully => 'Palestra eliminata con successo';

  @override
  String get failedToDeleteGym => 'Impossibile eliminare la palestra';

  @override
  String get birthdate => 'Data di nascita';

  @override
  String get gender => 'Sesso';

  @override
  String get language => 'Lingua';

  @override
  String get height => 'Altezza';

  @override
  String get weight => 'Peso';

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
  String get goals => 'Obiettivi';

  @override
  String get injuries => 'Infortuni';

  @override
  String get limitations => 'Limitazioni';

  @override
  String get conditions => 'Condizioni';

  @override
  String get favorites => 'Preferiti';

  @override
  String get personalDetails => 'Dati Personali';

  @override
  String get healthAndGoals => 'Salute e Obiettivi';

  @override
  String get exercises => 'Esercizi';

  @override
  String get equipment => 'Attrezzatura';

  @override
  String startedDate(String date) {
    return 'Inizio: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Anno: $year';
  }

  @override
  String get myGyms => 'Palestre';

  @override
  String get addGym => 'Aggiungi Palestra';

  @override
  String get noGymsAddedYet => 'Nessuna palestra aggiunta';

  @override
  String get addYourFirstGym => 'Aggiungi la Tua Prima Palestra';

  @override
  String get removeDefault => 'Rimuovi Predefinita';

  @override
  String get setAsDefault => 'Imposta come Predefinita';

  @override
  String get edit => 'Modifica';

  @override
  String get quickActions => 'Azioni Rapide';

  @override
  String get dangerZone => 'Zona Pericolosa';

  @override
  String get completeYourProfile => 'Completa il Tuo Profilo';

  @override
  String get updateYourProfileInfo => 'Aggiorna le tue info qui sotto.';

  @override
  String get pleaseCompleteProfile => 'Completa il profilo. * = obbligatorio.';

  @override
  String get firstName => 'Nome';

  @override
  String get lastName => 'Cognome';

  @override
  String get birthDate => 'Data di Nascita';

  @override
  String get male => 'Maschio';

  @override
  String get female => 'Femmina';

  @override
  String get selectLanguage => 'Seleziona lingua';

  @override
  String get heightCm => 'Altezza (cm)';

  @override
  String get weightKg => 'Peso (kg)';

  @override
  String get required => 'Obbligatorio';

  @override
  String get invalid => 'Non valido';

  @override
  String get pleaseSelectBirthDate =>
      'Per favore seleziona la tua data di nascita';

  @override
  String get pleaseAddAtLeastOneGoal =>
      'Per favore aggiungi almeno un obiettivo';

  @override
  String get pleaseSelectLanguage => 'Per favore seleziona la tua lingua';

  @override
  String get addAGoal => 'Aggiungi un obiettivo';

  @override
  String get injuryDescription => 'Descrizione infortunio';

  @override
  String get year => 'Anno';

  @override
  String get addALimitation => 'Aggiungi una limitazione';

  @override
  String get addACondition => 'Aggiungi una condizione';

  @override
  String get favoriteExercisesHint => 'es. squat, trazioni, corsa';

  @override
  String get favoriteEquipmentHint => 'es. manubri, bilanciere, kettlebell';

  @override
  String get saveChanges => 'Salva Modifiche';

  @override
  String get saveProfile => 'Salva Profilo';

  @override
  String get optionalLeaveEmpty => '(Opzionale)';

  @override
  String get optionalExercisesPrefer => '(Opzionale)';

  @override
  String get optionalEquipmentPrefer => '(Opzionale)';

  @override
  String get optionalWorkoutTypesPrefer => '(Opzionale)';

  @override
  String get favoriteExercises => 'Esercizi Preferiti';

  @override
  String get favoriteEquipment => 'Attrezzatura Preferita';

  @override
  String get favoriteWorkoutTypes => 'Tipi di allenamento';

  @override
  String get workoutTypeStrength => 'Forza';

  @override
  String get workoutTypeStrengthDescription =>
      'Costruisci forza massimale con carichi pesanti e recupero completo';

  @override
  String get workoutTypeSupersets => 'Superserie';

  @override
  String get workoutTypeSupersetsDescription =>
      'Abbina muscoli opposti in sequenza per un allenamento efficiente';

  @override
  String get workoutTypeCircuit => 'Circuito';

  @override
  String get workoutTypeCircuitDescription =>
      'Passa tra stazioni con riposo minimo per il condizionamento';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Ogni minuto: completa le ripetizioni e riposa fino al minuto successivo';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'Quanti più round possibili entro il tempo limite';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Alterna esplosioni ad alta intensità con brevi recuperi';

  @override
  String get workoutTypeForTime => 'For Time';

  @override
  String get workoutTypeForTimeDescription =>
      'Completa l\'allenamento il più velocemente possibile';

  @override
  String get workoutTypeEndurance => 'Resistenza';

  @override
  String get workoutTypeEnduranceDescription =>
      'Sforzo prolungato a intensità moderata per la capacità aerobica';

  @override
  String get workoutTypeMobility => 'Mobilità';

  @override
  String get workoutTypeMobilityDescription =>
      'Migliora l\'ampiezza di movimento e la salute articolare';

  @override
  String get methodologyOptional => 'Metodologia (opzionale)';

  @override
  String get trainingTypeOptional => 'Tipo di allenamento (opzionale)';

  @override
  String get trainingTypeAuto => 'Auto';

  @override
  String get trainingTypeFreeWeights => 'Pesi liberi';

  @override
  String get trainingTypeMachinesCables => 'Macchine e cavi';

  @override
  String get trainingTypeBodyweight => 'Corpo libero';

  @override
  String get trainingTypeBands => 'Bande elastiche';

  @override
  String get trainingTypeSpecial => 'Altro / Speciale';

  @override
  String get methodologyAuto => 'Auto';

  @override
  String get goalsOptional => 'Obiettivi (opzionale)';

  @override
  String get musclesOptional => 'Muscoli (opzionale)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Avanzate';

  @override
  String get failedToUpdateProfile => 'Impossibile aggiornare il profilo';

  @override
  String get activity => 'Attività';

  @override
  String get noTrainingsYet => 'Nessun allenamento';

  @override
  String get generateFirstTraining => 'Crea il primo allenamento da Home';

  @override
  String get noTrainingAvailable => 'Nessun allenamento. Generane uno.';

  @override
  String get availableTrainings => 'Allenamenti disponibili';

  @override
  String get pastTrainings => 'Allenamenti passati';

  @override
  String get stale => 'Obsoleto';

  @override
  String get today => 'Oggi';

  @override
  String get yesterday => 'Ieri';

  @override
  String daysAgo(int count) {
    return '${count}g fa';
  }

  @override
  String get available => 'Disponibili';

  @override
  String get completed => 'Completato';

  @override
  String get completedSingular => 'Completato';

  @override
  String get noPastTrainings => 'Nessun allenamento completato';

  @override
  String get copied => 'Copiato';

  @override
  String durationMin(int minutes) {
    return '$minutes min';
  }

  @override
  String durationHr(int hours) {
    return '$hours ora';
  }

  @override
  String durationHrMin(int hours, int minutes) {
    return '$hours ore $minutes min';
  }

  @override
  String get failedToLoadTrainings => 'Impossibile caricare gli allenamenti';

  @override
  String get startTraining => 'Inizia Allenamento';

  @override
  String get cloneTraining => 'Clona Allenamento';

  @override
  String get addPartner => 'Aggiungi Partner';

  @override
  String get shareWithUser => 'Condividi con Utente';

  @override
  String get deleteTraining => 'Elimina Allenamento';

  @override
  String get leaveTraining => 'Abbandona Allenamento';

  @override
  String get reportIssue => 'Segnala problema';

  @override
  String deleteTrainingConfirmation(String name) {
    return 'Eliminare \"$name\"? Non può essere annullato.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return 'Abbandonare \"$name\"? Non lo vedrai più.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return 'Aggiungere $userName come partner a \"$trainingName\"?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return 'Clonare \"$name\" nei tuoi allenamenti?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return 'Condividere \"$trainingName\" con $userName?';
  }

  @override
  String get trainingDeletedSuccessfully =>
      'Allenamento eliminato con successo';

  @override
  String get failedToDeleteTraining => 'Impossibile eliminare l\'allenamento';

  @override
  String get leftTrainingSuccessfully => 'Allenamento abbandonato con successo';

  @override
  String get partnerAddedSuccessfully => 'Partner aggiunto con successo';

  @override
  String get failedToAddPartner => 'Impossibile aggiungere il partner';

  @override
  String get trainingSharedSuccessfully => 'Allenamento condiviso con successo';

  @override
  String get failedToShareTraining => 'Impossibile condividere l\'allenamento';

  @override
  String get trainingCloned => 'Allenamento clonato';

  @override
  String get failedToCloneTraining => 'Impossibile clonare l\'allenamento';

  @override
  String get trainingMarkedAsComplete => 'Allenamento completato';

  @override
  String get failedToCompleteTraining =>
      'Impossibile completare l\'allenamento';

  @override
  String get feedback => 'Feedback';

  @override
  String get feedbackUpdated => 'Feedback aggiornato';

  @override
  String get failedToUpdateFeedback => 'Impossibile aggiornare il feedback';

  @override
  String get reportSubmitted => 'Segnalazione inviata';

  @override
  String get failedToSubmitReport => 'Impossibile inviare la segnalazione';

  @override
  String get shuffleExercise => 'Cambia esercizio';

  @override
  String get exerciseShuffled => 'Esercizio cambiato';

  @override
  String get failedToShuffleExercise => 'Impossibile cambiare esercizio';

  @override
  String get strategy => 'Strategia';

  @override
  String get typeSelection => 'Selezione Tipo';

  @override
  String get progression => 'Progressione';

  @override
  String get constraints => 'Vincoli';

  @override
  String get researchApplied => 'Ricerche Applicate';

  @override
  String get targetMuscles => 'Muscoli Target';

  @override
  String get naming => 'Denominazione';

  @override
  String get trainingRoutines => 'Allenamento';

  @override
  String get noEquipment => 'Nessuna attrezzatura';

  @override
  String blockNumber(int number) {
    return 'Blocco $number';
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
    return '${seconds}s riposo';
  }

  @override
  String repsCount(int count) {
    return '$count ripetizioni';
  }

  @override
  String weightKgValue(double value) {
    return '$value kg';
  }

  @override
  String get markAsComplete => 'Segna come Completato';

  @override
  String get updateFeedback => 'Aggiorna Feedback';

  @override
  String get references => 'Riferimenti';

  @override
  String get literature => 'Letteratura';

  @override
  String get request => 'Richiesta';

  @override
  String get describeIssue => 'Descrivi il problema...';

  @override
  String get submit => 'Invia';

  @override
  String get close => 'Chiudi';

  @override
  String get add => 'Aggiungi';

  @override
  String get update => 'Aggiorna';

  @override
  String get clone => 'Clona';

  @override
  String get copySummary => 'Copia Sintesi';

  @override
  String get summaryCopied => 'Sintesi copiata negli appunti';

  @override
  String get routineWarmup => 'Riscaldamento';

  @override
  String get routineWork => 'Lavoro';

  @override
  String get routineCooldown => 'Defaticamento';

  @override
  String get share => 'Condividi';

  @override
  String get leave => 'Abbandona';

  @override
  String get tapToStart => 'Tocca per iniziare';

  @override
  String get tapWhenDone => 'Tocca quando hai finito';

  @override
  String get trainingCompleted => 'Allenamento Completato!';

  @override
  String greatJobCompleting(String name) {
    return 'Ottimo lavoro con $name';
  }

  @override
  String get done => 'Fatto';

  @override
  String get complete => 'Completa';

  @override
  String routineCounter(int current, int total) {
    return 'Routine $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Blocco $current/$total';
  }

  @override
  String get exitTraining => 'Uscire dall\'Allenamento?';

  @override
  String get whatWouldYouLikeToDo => 'Cosa fare?';

  @override
  String get exit => 'Esci';

  @override
  String get continueTraining => 'Continua';

  @override
  String get stop => 'Ferma';

  @override
  String get stopTraining => 'Fermare l\'Allenamento?';

  @override
  String get stopTrainingConfirm => 'Il progresso del timer andrà perso.';

  @override
  String get failedToMarkComplete => 'Impossibile completare l\'allenamento';

  @override
  String get durationMinutes => 'Durata (minuti)';

  @override
  String get bodyweight => 'Corpo libero';

  @override
  String get gym => 'Palestra';

  @override
  String get custom => 'Altro';

  @override
  String get noEquipmentBodyweightOnly => 'Solo corpo libero';

  @override
  String get noGymsDefinedCreateOne =>
      'Nessuna palestra. Creane una nel profilo.';

  @override
  String get selectAGym => 'Seleziona una palestra';

  @override
  String get addEquipment => 'Aggiungi Attrezzatura';

  @override
  String get addEquipmentAvailable => 'Aggiungi l\'attrezzatura disponibile';

  @override
  String get includeWarmupCooldown => 'Riscaldamento e defaticamento';

  @override
  String get equipmentPlaceholder => 'es. Bilanciere, Manubri';

  @override
  String get customPromptOptional => 'Prompt Personalizzato (opzionale)';

  @override
  String get defaultPrompt => 'Prompt Predefinito';

  @override
  String get defaultPromptHint =>
      'Indicazioni fisse aggiunte a ogni allenamento generato, es. evita salti ad alto impatto';

  @override
  String get useDefaultPrompt => 'Usa prompt profilo';

  @override
  String get noProfilePromptSet =>
      'Nessun prompt profilo impostato. Aggiungilo nel profilo per attivarlo.';

  @override
  String get focusOnUpperBody =>
      'es. Concentrati sulla parte superiore del corpo';

  @override
  String get trainingPartnersOptional => 'Partner';

  @override
  String get generatingTraining => 'Generazione allenamento in corso...';

  @override
  String get thisMayTakeAMoment => 'Potrebbe richiedere qualche momento';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Generazione fallita, nuovo tentativo #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully =>
      'Allenamento generato con successo!';

  @override
  String get failedToGenerateTraining => 'Impossibile generare l\'allenamento';

  @override
  String get generationAlreadyInProgress =>
      'Un allenamento è già in fase di generazione. Attendi che finisca.';

  @override
  String get stillGenerating => 'Ancora in generazione...';

  @override
  String get generate => 'Genera';

  @override
  String get generationStepAnalyzeRecovery => 'Analizzo i dati di recupero...';

  @override
  String get generationStepReviewHistory => 'Revisione allenamenti recenti...';

  @override
  String get generationStepCheckConstraints => 'Verifico i vincoli...';

  @override
  String get generationStepPickType => 'Scelgo il tipo di allenamento...';

  @override
  String get generationStepPickStrategy => 'Scelgo la strategia...';

  @override
  String get generationStepSelectExercises => 'Seleziono gli esercizi...';

  @override
  String get generationStepProgramLoad => 'Programmo serie e ripetizioni...';

  @override
  String get generationStepWriteCopy => 'Scrivo i dettagli della sessione...';

  @override
  String get generationStepStructure => 'Finalizzazione...';

  @override
  String get generationStepDeriveParams => 'Sto pianificando la sessione...';

  @override
  String get generationStepTargetMuscles => 'Scelgo i muscoli da allenare...';

  @override
  String get editGym => 'Modifica Palestra';

  @override
  String get gymName => 'Nome Palestra';

  @override
  String get gymNamePlaceholder => 'es. Palestra Casa, Virgin Active';

  @override
  String get availableWeights => 'Pesi Disponibili';

  @override
  String get availableWeightsHint =>
      'Configura le opzioni di peso per i modificatori con peso in questa palestra.';

  @override
  String get noEquipmentAddedYet => 'Nessuna attrezzatura aggiunta';

  @override
  String get pleaseEnterGymName =>
      'Per favore inserisci il nome della palestra';

  @override
  String get addAllEquipment => 'Aggiungi Tutto';

  @override
  String get failedToLoadEquipment => 'Impossibile caricare le attrezzature';

  @override
  String get selectUser => 'Seleziona Utente';

  @override
  String get searchByName => 'Cerca per nome';

  @override
  String get noUsersAvailable => 'Nessun utente disponibile';

  @override
  String get noMatchingUsers => 'Nessun utente corrispondente';

  @override
  String get noMatchingEquipment => 'Nessuna attrezzatura corrispondente';

  @override
  String get instructions => 'Istruzioni';

  @override
  String get howWasYourTraining => 'Com\'è andato l\'allenamento?';

  @override
  String get anyAdditionalComments => 'Commenti aggiuntivi?';

  @override
  String get actualDuration => 'Durata effettiva (min)';

  @override
  String get performedValues => 'Valori effettivi';

  @override
  String get notPerformed => 'Non svolto';

  @override
  String get repsLabel => 'Ripetizioni';

  @override
  String get durationSecondsLabel => 'Durata (s)';

  @override
  String get impossible => 'Non riesco';

  @override
  String get tooHard => 'Troppo difficile';

  @override
  String get ok => 'OK';

  @override
  String get easy => 'Facile';

  @override
  String get tooEasy => 'Troppo facile';

  @override
  String get flag => 'Segnala';

  @override
  String get profile => 'Profilo';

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
    return 'Prossimo: $name';
  }

  @override
  String get rest => 'Riposo';

  @override
  String get upcoming => 'In arrivo';

  @override
  String get yourProgress => 'I tuoi progressi';

  @override
  String trainingsCompleted(int count) {
    return '$count allenamenti completati';
  }

  @override
  String get completedTrainings => 'allenamenti completati';

  @override
  String get partneredTrainings => 'allenamenti in coppia';

  @override
  String get muscleActivity => 'Attività muscolare';

  @override
  String get failedToLoadProgress => 'Impossibile caricare i progressi';

  @override
  String get noProgressYet =>
      'Completa gli allenamenti per vedere i tuoi progressi';

  @override
  String get calibration => 'Calibrazione';

  @override
  String get calibrationAutoOnlyHint =>
      'Durante la calibrazione è disponibile solo la generazione automatica — puoi comunque aggiungere un partner, cambiare la durata o scegliere palestra e attrezzatura';

  @override
  String get calibrationGlobal => 'Globale';

  @override
  String get calibrationNeeded =>
      'Completa il tuo primo allenamento perché Vigor possa calibrare le raccomandazioni al tuo livello';

  @override
  String get calibrationDescription =>
      'Durante la calibrazione, la piattaforma raccoglie dati dai tuoi feedback per fare un primo assessment sul tuo stato di forma e il tuo livello';

  @override
  String get calibrationInProgress =>
      'I tuoi allenamenti diventano più intelligenti ad ogni sessione';

  @override
  String get calibrationTrainingNote =>
      'Questo allenamento potrebbe non corrispondere pienamente ai tuoi obiettivi — il sistema sta ancora imparando il tuo livello e dà priorità alla varietà dei movimenti per costruire un profilo completo';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total gruppi muscolari calibrati';
  }

  @override
  String get capabilities => 'Capacità';

  @override
  String get muscleHeatMap => 'Mappa Muscolare';

  @override
  String get heatResting => 'A riposo';

  @override
  String get heatRecovered => 'Recuperato';

  @override
  String get heatActive => 'Attivo';

  @override
  String get heatWarm => 'Caldo';

  @override
  String get heatHot => 'Intenso';

  @override
  String get noTrainingsCompletedYet =>
      'Inizia ad allenarti per vedere qualcosa qui';

  @override
  String get theme => 'Tema';

  @override
  String get themeAuto => 'Auto';

  @override
  String get themeLight => 'Chiaro';

  @override
  String get themeDark => 'Scuro';

  @override
  String get themeAutoDescription => 'Segui le impostazioni di sistema';

  @override
  String get appearance => 'Aspetto';

  @override
  String get trainingDefaults => 'Predefiniti';

  @override
  String get defaultDuration => 'Durata Allenamento';

  @override
  String get warmupCooldown => 'Riscaldamento e defaticamento';

  @override
  String get timer => 'Timer';

  @override
  String get intervalJingle => 'Fischietto al cambio intervallo';

  @override
  String get duckOtherAudio => 'Abbassa altro audio';

  @override
  String get duckOtherAudioDescription =>
      'Riduce il volume della musica e altre app durante il fischietto';

  @override
  String get liveTimerNotification => 'Notifica timer live';

  @override
  String get liveTimerNotificationDescription =>
      'Mostra il tempo trascorso e i controlli nella barra di stato durante l\'allenamento';

  @override
  String get goalHypertrophy => 'Massa Muscolare';

  @override
  String get goalHypertrophyDescription =>
      'Aumenta la massa muscolare con allenamenti di resistenza mirati';

  @override
  String get goalFatLoss => 'Perdita di Grasso';

  @override
  String get goalFatLossDescription =>
      'Brucia calorie e riduci il grasso corporeo con allenamenti ad alta intensità';

  @override
  String get goalToning => 'Tonificazione';

  @override
  String get goalToningDescription =>
      'Sviluppa muscoli definiti e un aspetto tonico';

  @override
  String get goalPosture => 'Postura';

  @override
  String get goalPostureDescription =>
      'Rinforza schiena e core per un migliore allineamento';

  @override
  String get goalRehabilitation => 'Riabilitazione';

  @override
  String get goalRehabilitationDescription =>
      'Esercizi sicuri e controllati per il recupero da infortuni';

  @override
  String get goalWellness => 'Benessere';

  @override
  String get goalWellnessDescription =>
      'Allenamenti equilibrati per la salute e il rilassamento';

  @override
  String get goalFlexibility => 'Flessibilità';

  @override
  String get goalFlexibilityDescription =>
      'Migliora la mobilità con stretching e lavoro articolare';

  @override
  String get goalSports => 'Prestazione Sportiva';

  @override
  String get goalSportsDescription =>
      'Potenzia le capacità atletiche con allenamenti di forza e agilità';

  @override
  String get lastSevenDays => 'Ultimi 7 giorni';

  @override
  String get trainingPlan => 'Piano di Allenamento';

  @override
  String get sessionsPerWeek => 'Sessioni a settimana';

  @override
  String get sessionDuration => 'Durata sessione';

  @override
  String get preferredTime => 'Orario preferito';

  @override
  String get recommendedTime => 'Orario suggerito';

  @override
  String get methodologyMix => 'Mix metodologie';

  @override
  String get pastWeeks => 'Settimane passate';

  @override
  String get weeklyTarget => 'Obiettivo Settimanale';

  @override
  String daysLeft(int count) {
    return '$count giorni rimasti';
  }

  @override
  String get recommended => 'Consigliato';

  @override
  String get duration => 'Durata';

  @override
  String get familyHorizontalPush => 'Spinta';

  @override
  String get familyHorizontalPull => 'Tirata';

  @override
  String get familyVerticalPush => 'Spinta verticale';

  @override
  String get familyVerticalPull => 'Trazione';

  @override
  String get familySquat => 'Squat';

  @override
  String get familyHinge => 'Cerniera';

  @override
  String get familyCore => 'Core';

  @override
  String get familyCarry => 'Trasporto';

  @override
  String get familyCardio => 'Cardio';

  @override
  String get familyMobility => 'Mobilità';

  @override
  String get familyBalance => 'Equilibrio';

  @override
  String get trainingQuality => 'Come ti è sembrato l\'allenamento?';

  @override
  String get trainingQualityHint =>
      'Ci aiuta a valutare la qualità dell\'allenamento generato';

  @override
  String get qualityReasonHint => 'Cosa potrebbe essere migliorato?';

  @override
  String get good => 'Buono';

  @override
  String get bad => 'Scarso';

  @override
  String get loadingMsg1 => 'Analisi del tuo profilo...';

  @override
  String get loadingMsg2 => 'Selezione esercizi...';

  @override
  String get loadingMsg3 => 'Costruzione della routine...';

  @override
  String get loadingMsg4 => 'Calcolo del volume di allenamento...';

  @override
  String get loadingMsg5 => 'Ottimizzazione delle pause...';

  @override
  String get loadingMsg6 => 'Consultazione ricerche scientifiche...';

  @override
  String get loadingMsg7 => 'Bilanciamento dei gruppi muscolari...';

  @override
  String get loadingMsg8 => 'Creazione percorso di progressione...';

  @override
  String get loadingMsg9 => 'Regolazione dell\'intensità...';

  @override
  String get loadingMsg10 => 'Revisione dei pattern di movimento...';

  @override
  String get loadingMsg11 => 'Valutazione dei tempi di recupero...';

  @override
  String get loadingMsg12 => 'Scelta delle varianti di esercizio...';

  @override
  String get loadingMsg13 => 'Strutturazione dei blocchi...';

  @override
  String get loadingMsg14 => 'Definizione degli intervalli...';

  @override
  String get loadingMsg15 => 'Applicazione delle scienze motorie...';

  @override
  String get loadingMsg16 => 'Progettazione del riscaldamento...';

  @override
  String get loadingMsg18 => 'Valutazione distribuzione dei carichi...';

  @override
  String get loadingMsg19 => 'Personalizzazione della sessione...';

  @override
  String get loadingMsg20 => 'Quasi pronto...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Ottimizzazione per $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Adattamento in base agli infortuni...';

  @override
  String get loadingMsgFavorites => 'Priorità ai tuoi esercizi preferiti...';

  @override
  String get loadingMsgConditions => 'Adattamento alle tue condizioni...';

  @override
  String loadingMsgMethodology(String methodology) {
    return 'Progettazione sessione $methodology...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Allenamento con $type...';
  }

  @override
  String get loadingMsgPartners => 'Coordinamento allenamento in coppia...';

  @override
  String loadingMsgGym(String gym) {
    return 'Caricamento attrezzatura di $gym...';
  }

  @override
  String get loadingMsgHistory => 'Analisi delle sessioni recenti...';

  @override
  String get loadingRetryMsg1 => 'hmm, non è venuto bene — riprovo';

  @override
  String get loadingRetryMsg2 => 'ci riprovo...';

  @override
  String get loadingRetryMsg3 => 'non proprio — ancora un tentativo';

  @override
  String get loadingRetryMsg4 => 'un altro tentativo, un attimo';

  @override
  String get loadingRetryMsg5 => 'oops, ricalibro...';

  @override
  String get loadingRetryMsg6 => 'quasi ci siamo — riprovo';

  @override
  String nSelected(int count) {
    return '$count selezionati';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return 'Eliminare $count allenamenti?';
  }

  @override
  String get trainingsDeletedSuccessfully =>
      'Allenamenti eliminati con successo';

  @override
  String get shareByLink => 'Condividi Link';

  @override
  String get addToMyTrainings => 'Aggiungi ai Miei Allenamenti';

  @override
  String get goToTraining => 'Vai all\'Allenamento';

  @override
  String sharedBy(String name) {
    return 'Condiviso da $name';
  }

  @override
  String get linkCopied => 'Link copiato negli appunti';

  @override
  String get trainingNotFound => 'Allenamento non trovato';

  @override
  String get trainingAddedSuccessfully => 'Allenamento aggiunto con successo';

  @override
  String get failedToAddTraining => 'Impossibile aggiungere l\'allenamento';

  @override
  String get loginToAdd => 'Accedi per aggiungere questo allenamento';

  @override
  String get pendingFeedbacks => 'Feedback in sospeso';

  @override
  String get pendingFeedbacksDescription =>
      'Alcuni dei tuoi allenamenti sono completati ma non hanno ancora il tuo feedback. Il feedback aiuta a migliorare le raccomandazioni per i tuoi futuri allenamenti.';

  @override
  String get equipmentPartner => 'Compagno';

  @override
  String get equipmentBalanceBoard => 'Tavola di Equilibrio';

  @override
  String get equipmentBand => 'Elastico';

  @override
  String get equipmentBarbell => 'Bilanciere';

  @override
  String get equipmentBench => 'Panca';

  @override
  String get equipmentBox => 'Box';

  @override
  String get equipmentBosuBall => 'Bosu Ball';

  @override
  String get equipmentCable => 'Cavo';

  @override
  String get equipmentDipStation => 'Stazione per Dip';

  @override
  String get equipmentDumbbell => 'Manubrio';

  @override
  String get equipmentEllipticalMachine => 'Ellittica';

  @override
  String get equipmentEzBarbell => 'Bilanciere EZ';

  @override
  String get equipmentHammer => 'Mazza';

  @override
  String get equipmentKettlebell => 'Kettlebell';

  @override
  String get equipmentMedicineBall => 'Palla Medica';

  @override
  String get equipmentOlympicBarbell => 'Bilanciere Olimpico';

  @override
  String get equipmentPullUpBar => 'Sbarra per Trazioni';

  @override
  String get equipmentResistanceBand => 'Elastico di Resistenza';

  @override
  String get equipmentRings => 'Anelli';

  @override
  String get equipmentRoller => 'Rullo';

  @override
  String get equipmentRope => 'Corda';

  @override
  String get equipmentRowingMachine => 'Vogatore';

  @override
  String get equipmentSkiergMachine => 'SkiErg';

  @override
  String get equipmentSmithMachine => 'Macchina Smith';

  @override
  String get equipmentStabilityBall => 'Palla Svizzera';

  @override
  String get equipmentStationaryBike => 'Cyclette';

  @override
  String get equipmentStepmillMachine => 'Scala Mobile';

  @override
  String get equipmentTire => 'Copertone';

  @override
  String get equipmentTreadmill => 'Tapis Roulant';

  @override
  String get equipmentTrapBar => 'Bilanciere Esagonale';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Ergometro per Braccia';

  @override
  String get equipmentWheelRoller => 'Ruota per Addominali';

  @override
  String get muscleChest => 'Petto';

  @override
  String get muscleBack => 'Schiena';

  @override
  String get muscleShoulders => 'Spalle';

  @override
  String get muscleArms => 'Braccia';

  @override
  String get muscleCore => 'Core';

  @override
  String get muscleGlutes => 'Glutei';

  @override
  String get muscleLegs => 'Gambe';

  @override
  String get modifierWeightedVest => 'Giubbotto Zavorrato';

  @override
  String get modifierParallettes => 'Parallele Basse';

  @override
  String get modifierAnkleWeights => 'Cavigliere con Pesi';

  @override
  String get modifierDipBelt => 'Cintura per Dip';

  @override
  String get modifierPushUpBars => 'Maniglie per Flessioni';

  @override
  String get modifierResistanceBands => 'Elastici di Resistenza';

  @override
  String get modifierWeight => 'Peso';

  @override
  String get modifierWristWeights => 'Pesi da polso';

  @override
  String get healthData => 'Dati salute';

  @override
  String get healthConnected => 'Connesso';

  @override
  String get healthSynchronizing => 'Sincronizzazione...';

  @override
  String get healthSynchronized => 'Sincronizzato';

  @override
  String get healthSynchronize => 'Sincronizza ora';

  @override
  String get healthNotConnected => 'Non connesso';

  @override
  String get healthNativeOnly => 'Disponibile su iOS e Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Creazione dei tuoi riferimenti personali ($days/14 giorni)';
  }

  @override
  String get healthSyncNoData =>
      'Nessun dato sanitario trovato sul dispositivo';

  @override
  String get healthSyncFailed => 'Sync failed';

  @override
  String healthSyncFailedDetail(String error) {
    return 'Data read from device but upload failed: $error';
  }

  @override
  String get healthSyncTypeFull => 'Completa';

  @override
  String get healthSyncTypeIncremental => 'Incrementale';

  @override
  String healthSourceData(int metrics, int sessions) {
    return '$metrics metriche · $sessions sessioni';
  }

  @override
  String get healthBackend => 'Backend';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days giorni · $sessions sessioni';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Disconnetti ed elimina dati';

  @override
  String get healthDisconnectConfirmation =>
      'Disconnettere i dati salute? Tutti i dati sincronizzati verranno eliminati. Questa azione è irreversibile.';

  @override
  String get healthDisconnectedSuccessfully => 'Dati salute disconnessi';

  @override
  String get failedToDisconnectHealth =>
      'Impossibile disconnettere i dati salute';

  @override
  String get healthConnect => 'Connetti';

  @override
  String get healthMetrics => 'Dati Salute';

  @override
  String get healthAdjustment => 'Adattamento salute';

  @override
  String get healthPermissionsTitle => 'Connetti il tuo wearable';

  @override
  String get healthPermissionsDescription =>
      'Vigor legge i tuoi dati salute per personalizzare gli allenamenti. Migliori dati su sonno, recupero e attività significano raccomandazioni più intelligenti.';

  @override
  String get healthPermissionsReadOnly =>
      'Altezza e peso sincronizzati con Salute';

  @override
  String get healthPermissionsSleep => 'Durata e fasi del sonno';

  @override
  String get healthPermissionsHrv =>
      'Variabilità della frequenza cardiaca (HRV)';

  @override
  String get healthPermissionsRhr => 'Frequenza cardiaca a riposo';

  @override
  String get healthPermissionsSteps => 'Passi giornalieri';

  @override
  String get healthPermissionsWorkouts =>
      'Sessioni di allenamento e frequenza cardiaca';

  @override
  String get healthPermissionsGrant => 'Connetti dati salute';

  @override
  String get healthPermissionsSkip => 'Non ora';

  @override
  String get healthPermissionsGranted => 'Dati salute connessi';

  @override
  String get healthPermissionsDenied => 'I permessi non sono stati concessi';

  @override
  String get healthOnboardingTitle => 'Connetti il tuo wearable';

  @override
  String get healthOnboardingDescription =>
      'Connetti i tuoi dati salute e Vigor adatterà il tuo allenamento a come dormi, recuperi e ti muovi.';

  @override
  String get healthOnboardingConnect => 'Connetti';

  @override
  String get healthOnboardingDismiss => 'Forse più tardi';

  @override
  String get readinessTitle => 'Prontezza di oggi';

  @override
  String get readinessGreen => 'Allenati oggi!';

  @override
  String get readinessYellow => 'Vai piano oggi';

  @override
  String get readinessRed => 'Riposa, sei scarico';

  @override
  String get readinessWellDone => 'Ben fatto oggi!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Ben fatto: hai già fatto il tuo allenamento di oggi e il recupero è solido.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Ben fatto: hai già fatto il tuo allenamento di oggi. Il recupero non è ancora completo.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Ben fatto: hai già fatto il tuo allenamento di oggi. Il recupero è basso, ora riposa.';

  @override
  String get readinessMetricSleep => 'Sonno';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'FC a riposo';

  @override
  String get readinessMetricBaseline => 'Baseline';

  @override
  String get readinessMetricAvg7Days => 'Media 7 giorni';

  @override
  String get readinessMetricLoad => 'Carico recente';

  @override
  String get readinessLoadVigor => 'Allenamenti Vigor';

  @override
  String get readinessLoadExternal => 'Attività esterne';

  @override
  String get readinessLast3Days => 'Ultimi 3 giorni';

  @override
  String get readinessLast7Days => 'Ultimi 7 giorni';

  @override
  String get readinessSummaryGreen =>
      'Sei pronto per allenarti oggi: il recupero è solido.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'Sei pronto per allenarti oggi, anche se $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Oggi allenati con calma: il recupero non è completo.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Oggi allenati con calma: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Oggi meglio riposare: il recupero non è sufficiente.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Oggi meglio riposare: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'il sonno è stato un po\' corto';

  @override
  String get readinessDriverSleepStrong => 'hai dormito poco';

  @override
  String get readinessDriverHrvMild =>
      'la variabilità cardiaca è un po\' bassa';

  @override
  String get readinessDriverHrvStrong => 'la variabilità cardiaca è bassa';

  @override
  String get readinessDriverRhrMild =>
      'la frequenza cardiaca a riposo è un po\' alta';

  @override
  String get readinessDriverRhrStrong =>
      'la frequenza cardiaca a riposo è alta';

  @override
  String get readinessDriverLoad =>
      'il carico degli ultimi giorni è stato impegnativo';

  @override
  String get healthInstallHcTitle => 'Health Connect richiesto';

  @override
  String get healthInstallHcDescription =>
      'Health Connect è necessario per sincronizzare i dati del tuo wearable. Installalo dal Play Store.';

  @override
  String get healthInstallHc => 'Installa Health Connect';

  @override
  String get heartRate => 'Frequenza cardiaca';

  @override
  String get avgHr => 'FC media';

  @override
  String get maxHr => 'FC max';

  @override
  String get bpm => 'bpm';

  @override
  String get hrZones => 'Zone FC';

  @override
  String get hrZone1 => 'Zona 1';

  @override
  String get hrZone2 => 'Zona 2';

  @override
  String get hrZone3 => 'Zona 3';

  @override
  String get hrZone4 => 'Zona 4';

  @override
  String get hrZone5 => 'Zona 5';

  @override
  String get healthDailySleep => 'Sonno';

  @override
  String get healthDailyRestingHr => 'FC a riposo';

  @override
  String get healthDailyHrv => 'HRV';

  @override
  String get healthDailySteps => 'Passi';

  @override
  String get healthDailyCalories => 'Calorie';

  @override
  String get healthDailyNoData => 'Nessun dato salute';

  @override
  String get externalWorkout => 'Allenamento esterno';

  @override
  String get exerciseTypeRunning => 'Corsa';

  @override
  String get exerciseTypeWalking => 'Camminata';

  @override
  String get exerciseTypeBiking => 'Ciclismo';

  @override
  String get exerciseTypeYoga => 'Yoga';

  @override
  String get exerciseTypeSwimming => 'Nuoto';

  @override
  String get exerciseTypeHiking => 'Escursione';

  @override
  String get exerciseTypeStrengthTraining => 'Allenamento forza';

  @override
  String get exerciseTypeFunctionalStrengthTraining => 'Allenamento funzionale';

  @override
  String get exerciseTypeTraditionalStrengthTraining => 'Allenamento forza';

  @override
  String get exerciseTypeRunningTreadmill => 'Tapis roulant';

  @override
  String get exerciseTypeBikingStationary => 'Cyclette';

  @override
  String get exerciseTypeWalkingTreadmill => 'Camminata tapis roulant';

  @override
  String get exerciseTypeRowing => 'Canottaggio';

  @override
  String get exerciseTypePilates => 'Pilates';

  @override
  String get exerciseTypeDancing => 'Danza';

  @override
  String get exerciseTypeElliptical => 'Ellittica';

  @override
  String get exerciseTypeStairClimbing => 'Scale';

  @override
  String get exerciseTypeOther => 'Allenamento';

  @override
  String get appLogs => 'Log dell\'app';

  @override
  String get viewLogs => 'Visualizza log';

  @override
  String get exportLogs => 'Esporta log';

  @override
  String get clearLogs => 'Cancella log';

  @override
  String get noLogsYet => 'Nessun log registrato';

  @override
  String get logsCleared => 'Log cancellati';

  @override
  String logEntries(int count) {
    return '$count voci di log';
  }

  @override
  String get generateSession => 'Genera Sessione';

  @override
  String get flowSession => 'Sessione Benessere';

  @override
  String get flowSessionDescription =>
      'Yoga, stretching e mobilità per recupero e benessere';

  @override
  String get loadingMsgFlow1 => 'Individuando i muscoli allenati di recente...';

  @override
  String get loadingMsgFlow2 => 'Progettando il tuo flow di recupero...';

  @override
  String get loadingMsgFlow3 =>
      'Selezionando le posture per la tua mobilità...';

  @override
  String get loadingMsgFlow4 =>
      'Verificando i movimenti sicuri per gli infortuni...';

  @override
  String get loadingMsgFlow5 =>
      'Creando la tua sequenza di movimento consapevole...';

  @override
  String get noFlowSessionsYet => 'Nessuna sessione flow';

  @override
  String get generateFirstFlow =>
      'Genera la tua prima sessione flow per iniziare a recuperare e allungarti.';

  @override
  String get exerciseTypeAmericanFootball => 'Football Americano';

  @override
  String get exerciseTypeArchery => 'Tiro con l\'arco';

  @override
  String get exerciseTypeAustralianFootball => 'Football Australiano';

  @override
  String get exerciseTypeBadminton => 'Badminton';

  @override
  String get exerciseTypeBaseball => 'Baseball';

  @override
  String get exerciseTypeBasketball => 'Pallacanestro';

  @override
  String get exerciseTypeBoxing => 'Pugilato';

  @override
  String get exerciseTypeCardioDance => 'Cardio Dance';

  @override
  String get exerciseTypeCricket => 'Cricket';

  @override
  String get exerciseTypeCrossCountrySkiing => 'Sci di fondo';

  @override
  String get exerciseTypeCurling => 'Curling';

  @override
  String get exerciseTypeDownhillSkiing => 'Sci alpino';

  @override
  String get exerciseTypeFencing => 'Scherma';

  @override
  String get exerciseTypeGolf => 'Golf';

  @override
  String get exerciseTypeGymnastics => 'Ginnastica';

  @override
  String get exerciseTypeHandball => 'Pallamano';

  @override
  String get exerciseTypeHighIntensityIntervalTraining => 'HIIT';

  @override
  String get exerciseTypeHockey => 'Hockey';

  @override
  String get exerciseTypeJumpRope => 'Salto con la corda';

  @override
  String get exerciseTypeKickboxing => 'Kickboxing';

  @override
  String get exerciseTypeMartialArts => 'Arti marziali';

  @override
  String get exerciseTypeRacquetball => 'Racquetball';

  @override
  String get exerciseTypeRugby => 'Rugby';

  @override
  String get exerciseTypeSailing => 'Vela';

  @override
  String get exerciseTypeSkating => 'Pattinaggio';

  @override
  String get exerciseTypeSnowboarding => 'Snowboard';

  @override
  String get exerciseTypeSoccer => 'Calcio';

  @override
  String get exerciseTypeSoftball => 'Softball';

  @override
  String get exerciseTypeSquash => 'Squash';

  @override
  String get exerciseTypeTableTennis => 'Ping pong';

  @override
  String get exerciseTypeTennis => 'Tennis';

  @override
  String get exerciseTypeVolleyball => 'Pallavolo';

  @override
  String get exerciseTypeWaterPolo => 'Pallanuoto';

  @override
  String get exerciseTypeBarre => 'Barre';

  @override
  String get exerciseTypeBowling => 'Bowling';

  @override
  String get exerciseTypeClimbing => 'Arrampicata';

  @override
  String get exerciseTypeCooldown => 'Defaticamento';

  @override
  String get exerciseTypeCoreTraining => 'Core';

  @override
  String get exerciseTypeCrossTraining => 'Cross Training';

  @override
  String get exerciseTypeDiscSports => 'Frisbee';

  @override
  String get exerciseTypeEquestrianSports => 'Equitazione';

  @override
  String get exerciseTypeFishing => 'Pesca';

  @override
  String get exerciseTypeFitnessGaming => 'Fitness Gaming';

  @override
  String get exerciseTypeFlexibility => 'Flessibilità';

  @override
  String get exerciseTypeHandCycling => 'Handbike';

  @override
  String get exerciseTypeHunting => 'Caccia';

  @override
  String get exerciseTypeLacrosse => 'Lacrosse';

  @override
  String get exerciseTypeMindAndBody => 'Mente e Corpo';

  @override
  String get exerciseTypeMixedCardio => 'Cardio Misto';

  @override
  String get exerciseTypePaddleSports => 'Paddle';

  @override
  String get exerciseTypePickleball => 'Pickleball';

  @override
  String get exerciseTypePlay => 'Gioco';

  @override
  String get exerciseTypePreparationAndRecovery => 'Recupero';

  @override
  String get exerciseTypeSnowSports => 'Sport sulla neve';

  @override
  String get exerciseTypeSocialDance => 'Ballo';

  @override
  String get exerciseTypeStairs => 'Scale';

  @override
  String get exerciseTypeStepTraining => 'Step';

  @override
  String get exerciseTypeSurfing => 'Surf';

  @override
  String get exerciseTypeTaiChi => 'Tai Chi';

  @override
  String get exerciseTypeTrackAndField => 'Atletica';

  @override
  String get exerciseTypeWaterFitness => 'Acquagym';

  @override
  String get exerciseTypeWaterSports => 'Sport acquatici';

  @override
  String get exerciseTypeWheelchairRunPace => 'Carrozzina corsa';

  @override
  String get exerciseTypeWheelchairWalkPace => 'Carrozzina camminata';

  @override
  String get exerciseTypeWrestling => 'Lotta';

  @override
  String get exerciseTypeUnderwaterDiving => 'Immersione';

  @override
  String get exerciseTypeCalisthenics => 'Calisthenics';

  @override
  String get exerciseTypeFrisbeeDisc => 'Frisbee';

  @override
  String get exerciseTypeGuidedBreathing => 'Respirazione';

  @override
  String get exerciseTypeIceSkating => 'Pattinaggio su ghiaccio';

  @override
  String get exerciseTypeParagliding => 'Parapendio';

  @override
  String get exerciseTypeRockClimbing => 'Arrampicata';

  @override
  String get exerciseTypeRowingMachine => 'Vogatore';

  @override
  String get exerciseTypeScubaDiving => 'Subacquea';

  @override
  String get exerciseTypeSkiing => 'Sci';

  @override
  String get exerciseTypeSnowshoeing => 'Ciaspole';

  @override
  String get exerciseTypeStairClimbingMachine => 'Scale machine';

  @override
  String get exerciseTypeSwimmingOpenWater => 'Nuoto acque libere';

  @override
  String get exerciseTypeSwimmingPool => 'Nuoto in piscina';

  @override
  String get exerciseTypeWeightlifting => 'Sollevamento pesi';

  @override
  String get exerciseTypeWheelchair => 'Carrozzina';

  @override
  String get trajectory => 'Traiettoria';

  @override
  String get refine => 'Raffina';

  @override
  String get refineDescription =>
      'Descrivi cosa cambiare. Tutto il resto resta com\'è.';

  @override
  String get refinePromptHint =>
      'es. Sostituisci gli squat con le trazioni, rendilo più breve';

  @override
  String get aiUnavailableDuringCalibration =>
      'Non ancora disponibile: le funzioni AI si sbloccano al completamento della calibrazione';

  @override
  String get failedToRefineTraining => 'Impossibile raffinare l\'allenamento';

  @override
  String get stack => 'Stack';

  @override
  String get parentTraining => 'Allenamento padre';

  @override
  String get childTraining => 'Allenamento figlio';

  @override
  String get gymPrompt => 'Prompt Palestra';

  @override
  String get gymPromptHint =>
      'Indicazioni fisse per questa palestra, es. inizia con 5 minuti sul tapis roulant';

  @override
  String get useGymPrompt => 'Usa prompt palestra';

  @override
  String get muscleChallengeTitle => 'Quanto ha lavorato ogni muscolo?';

  @override
  String get muscleChallengeBarely => 'Poco';

  @override
  String get muscleChallengeRight => 'Giusto';

  @override
  String get muscleChallengeLimit => 'Al limite';

  @override
  String get jointPainTitle => 'Qualcosa ti ha fatto male?';

  @override
  String get stillSoreTitle => 'Ancora indolenziti dall\'ultima sessione?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Controllo finale non superato: $reason. Riparto da $node (tentativo $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'un rischio segnalato non è mitigato nel programma';

  @override
  String get finalizationReasonAdherence =>
      'un elemento esplicito della richiesta manca o è contraddetto';

  @override
  String get finalizationReasonCopyTruth =>
      'la descrizione dichiara qualcosa che il programma non contiene';

  @override
  String get finalizationReasonCoherence =>
      'la struttura della sessione è incoerente';

  @override
  String get finalizationReasonGate =>
      'il programma viola un vincolo rigido (attrezzatura, esclusione o controindicazione)';

  @override
  String get generationNodeDeriveParams => 'pianificazione della richiesta';

  @override
  String get generationNodeAnalyzeRecovery => 'analisi del recupero';

  @override
  String get generationNodeReviewHistory => 'revisione dello storico';

  @override
  String get generationNodeCheckConstraints => 'verifica dei vincoli';

  @override
  String get generationNodePickType => 'scelta del tipo';

  @override
  String get generationNodePickStrategy => 'scelta della strategia';

  @override
  String get generationNodeTargetMuscles => 'scelta dei muscoli';

  @override
  String get generationNodeSelectExercises => 'selezione degli esercizi';

  @override
  String get generationNodeProgramLoad => 'programmazione del carico';

  @override
  String get generationNodeWriteCopy => 'descrizione della sessione';

  @override
  String get sessionModeMobility => 'Mobilità';

  @override
  String get signInWithEmail => 'Accedi con email';

  @override
  String get createAccount => 'Crea account';

  @override
  String get haveAuthLink => 'Ho un link da un\'email';

  @override
  String get emailLabel => 'Email';

  @override
  String get passwordLabel => 'Password';

  @override
  String get confirmPasswordLabel => 'Conferma password';

  @override
  String get currentPasswordLabel => 'Password attuale';

  @override
  String get newPasswordLabel => 'Nuova password';

  @override
  String get signInAction => 'Accedi';

  @override
  String get forgotPassword => 'Password dimenticata?';

  @override
  String get invalidCredentials => 'Email o password non riconosciuti.';

  @override
  String get passwordLengthRule => 'Usa da 12 a 128 caratteri.';

  @override
  String get passwordMismatch => 'Le password non coincidono.';

  @override
  String get passwordEqualsEmail =>
      'La password deve differire dal nome nella email.';

  @override
  String get invalidEmail => 'Inserisci un indirizzo email valido.';

  @override
  String get checkMailTitle => 'Controlla la tua email';

  @override
  String get checkMailBody =>
      'Se l\'indirizzo può ricevere posta, un messaggio è in arrivo. Apri il link contenuto per continuare.';

  @override
  String get resendEmail => 'Invia di nuovo';

  @override
  String get resendSent =>
      'Richiesta inviata. Attendi qualche minuto prima di riprovare.';

  @override
  String get resetPasswordTitle => 'Reimposta password';

  @override
  String get sendResetLink => 'Invia link di reset';

  @override
  String get backToSignIn => 'Torna all\'accesso';

  @override
  String get verifyEmailTitle => 'Verifica la tua email';

  @override
  String get verifyEmailBody =>
      'Tocca il pulsante per confermare questo indirizzo e completare la creazione dell\'account.';

  @override
  String get verifyEmailAction => 'Verifica email';

  @override
  String get verifyEmailDone => 'Email verificata. Accedi per continuare.';

  @override
  String get alreadyRegisteredNotice =>
      'Questo indirizzo ha già un account. Accedi invece.';

  @override
  String get resetLinkBody =>
      'Scegli una nuova password. Tutte le sessioni attive verranno chiuse.';

  @override
  String get resetPasswordAction => 'Imposta nuova password';

  @override
  String get resetPasswordDone =>
      'Password aggiornata. Accedi con la nuova password.';

  @override
  String get authLinkInvalid =>
      'Questo link non è valido o è scaduto. Richiedine uno nuovo.';

  @override
  String get pasteLinkTitle => 'Incolla il link';

  @override
  String get pasteLinkHint => 'Link dall\'email';

  @override
  String get pasteLinkAction => 'Apri link';

  @override
  String get pasteLinkInvalid => 'Non sembra un link email di Vigor.';

  @override
  String get showPassword => 'Mostra password';

  @override
  String get hidePassword => 'Nascondi password';

  @override
  String get accountSection => 'Account';

  @override
  String get signInMethods => 'Metodi di accesso';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'Email e password';

  @override
  String get verifiedLabel => 'Verificata';

  @override
  String get noPasswordSet => 'Nessuna password impostata';

  @override
  String get passwordSet => 'Password impostata';

  @override
  String get setPasswordAction => 'Imposta password';

  @override
  String get changePasswordAction => 'Cambia password';

  @override
  String get linkGoogleAction => 'Collega Google';

  @override
  String get googleLinked => 'Google collegato.';

  @override
  String get linkDifferentEmailTitle => 'Indirizzo email diverso';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'L\'account Google usa $googleEmail, mentre questo account usa $accountEmail. Collegarlo comunque?';
  }

  @override
  String get linkGoogleConflict =>
      'Quell\'account Google è collegato a un altro account.';

  @override
  String get freshSignInRequired =>
      'Accedi di nuovo, poi imposta subito la password.';

  @override
  String get passwordUpdated => 'Password aggiornata.';

  @override
  String get genericAuthError => 'Qualcosa è andato storto. Riprova.';

  @override
  String get registrationsDisabled =>
      'Le iscrizioni sono chiuse. Accedi con un account esistente.';

  @override
  String get identitiesLoadError => 'Impossibile caricare i metodi di accesso.';

  @override
  String get retryAction => 'Riprova';

  @override
  String get linkGoogleConfirmAction => 'Collega comunque';

  @override
  String get overrideValues => 'Modifica valori effettivi';

  @override
  String get revertOverride => 'Ripristina';

  @override
  String get revertAllOverrides => 'Ripristina tutto';

  @override
  String get ratingRefersToProposed =>
      'Valuta la dose proposta inizialmente, non quella eseguita.';

  @override
  String proposedDose(String dose) {
    return 'Proposta: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Eseguita: $dose';
  }

  @override
  String get plansTitle => 'Schede';

  @override
  String get addPlan => 'Aggiungi scheda';

  @override
  String get noPlansYet => 'Nessuna scheda ancora';

  @override
  String get planArchived => 'Archiviata';

  @override
  String get planArchive => 'Archivia';

  @override
  String get planUnarchive => 'Ripristina';

  @override
  String planNextDay(String label) {
    return 'Prossimo: $label';
  }

  @override
  String planDaysCount(int count) {
    return '$count giorni';
  }

  @override
  String get planBuilderTitle => 'Nuova scheda';

  @override
  String get planEditTitle => 'Modifica scheda';

  @override
  String get planName => 'Nome scheda';

  @override
  String get planNamePlaceholder => 'es. Blocco forza A';

  @override
  String get planAddDay => 'Aggiungi giorno';

  @override
  String get planRemoveDay => 'Rimuovi giorno';

  @override
  String get planDayLabel => 'Etichetta giorno';

  @override
  String get planDayLabelPlaceholder => 'es. Gambe';

  @override
  String get planWorkArea => 'Lavoro';

  @override
  String get planAddWorkSection => 'Aggiungi sezione di lavoro';

  @override
  String get planWorkSectionLabel => 'Etichetta sezione (facoltativa)';

  @override
  String get planAddBlock => 'Aggiungi blocco';

  @override
  String get planBlockRepeats => 'Ripetizioni del blocco';

  @override
  String get planBlockRestSeconds =>
      'Riposo tra le ripetizioni (s, facoltativo)';

  @override
  String get planAddExercise => 'Aggiungi esercizio';

  @override
  String get planAddAlternative => 'Aggiungi alternativa (OPPURE)';

  @override
  String get planAlternativeOr => 'oppure';

  @override
  String get planRemove => 'Rimuovi';

  @override
  String get planWeightOptional => 'Peso prescritto (kg, facoltativo)';

  @override
  String get planRestOptionalSeconds =>
      'Riposo dopo l\'esercizio (s, facoltativo)';

  @override
  String get planRecapTitle => 'Riepilogo scheda';

  @override
  String get planRecapEdit => 'Torna a modificare';

  @override
  String get planConfirmSave => 'Conferma e salva';

  @override
  String get planSaved => 'Scheda salvata';

  @override
  String get planSaveFailed => 'Salvataggio scheda non riuscito';

  @override
  String get planValidationName => 'Dai un nome alla scheda';

  @override
  String get planValidationDayEmpty => 'Ogni giorno richiede almeno un blocco';

  @override
  String get planValidationBlockEmpty =>
      'Ogni blocco richiede almeno un esercizio';

  @override
  String get planValidationDose =>
      'Imposta ripetizioni o durata per ogni esercizio';

  @override
  String get planRestByVigor => 'Riposo impostato da Vigor';

  @override
  String get planMode => 'Scheda';

  @override
  String get planSelectPlan => 'Scheda';

  @override
  String get planNoPlansAvailable =>
      'Nessuna scheda attiva. Creane una nel profilo.';

  @override
  String get planSelectDay => 'Giorno';

  @override
  String planProposedDay(String label) {
    return 'Proposto: $label';
  }

  @override
  String get planPostponeTitle => 'Rimandare questa giornata di scheda?';

  @override
  String planPostponeMessage(int score) {
    return 'La prontezza è bassa ($score). La giornata di scheda resta in coda: oggi prova una sessione personalizzata o mobilità.';
  }

  @override
  String get planPostponeCustom => 'Sessione personalizzata';

  @override
  String get planPostponeMobility => 'Mobilità';

  @override
  String get planDeviationsTitle => 'Deviazioni dalla scheda';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise sostituito da $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise saltato';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise scambiato con $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Attrezzatura non disponibile';

  @override
  String get planDeviationReasonSafety => 'Sicurezza';

  @override
  String get swapExercise => 'Sostituisci esercizio';

  @override
  String get revertSwap => 'Annulla sostituzione';

  @override
  String proposedExercise(String exercise) {
    return 'Proposto: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Sostituzione da feedback';

  @override
  String get methodologyPlan => 'Scheda';

  @override
  String get planCatalogEmpty => 'Nessun esercizio corrisponde alla ricerca';

  @override
  String get planCatalogLoadFailed =>
      'Caricamento del catalogo esercizi non riuscito';

  @override
  String get planEmptyArea => 'Vuota';

  @override
  String get planMoveUp => 'Sposta su';

  @override
  String get planMoveDown => 'Sposta giù';

  @override
  String get planArchivedSuccessfully => 'Scheda archiviata';

  @override
  String get planUnarchivedSuccessfully => 'Scheda ripristinata';

  @override
  String get planImport => 'Importa scheda';

  @override
  String get planImportedSuccessfully => 'Scheda importata';

  @override
  String get planImportFailed => 'Importazione scheda fallita';

  @override
  String get planShareFailed => 'Condivisione scheda fallita';
}
