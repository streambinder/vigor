// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Spanish Castilian (`es`).
class AppLocalizationsEs extends AppLocalizations {
  AppLocalizationsEs([String locale = 'es']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Inicio';

  @override
  String get navActivity => 'Actividad';

  @override
  String get navProfile => 'Perfil';

  @override
  String get storageErrorTitle => 'Vigor - Error de almacenamiento';

  @override
  String get storageUnavailable => 'Almacenamiento no disponible';

  @override
  String get storageErrorMessage =>
      'Se requiere almacenamiento seguro. Verifica la configuración.';

  @override
  String get signInWithGoogle => 'Iniciar sesión con Google';

  @override
  String get signingIn => 'Iniciando sesión...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Error al inicializar Google Sign In';

  @override
  String signInError(String message) {
    return 'Error de inicio de sesión: $message';
  }

  @override
  String get googleSignInFailed => 'Inicio de sesión con Google fallido';

  @override
  String get failedToGetAuthToken =>
      'No se pudo obtener el token de autenticación';

  @override
  String errorProcessingSignIn(String message) {
    return 'Error al procesar el inicio de sesión: $message';
  }

  @override
  String get googleSignInInitializing =>
      'Google Sign In todavía se está inicializando...';

  @override
  String get readyToTrain => '¿Listo para entrenar?';

  @override
  String get generateTrainingDescription =>
      'Crea un entrenamiento adaptado a tus objetivos';

  @override
  String get generateTraining => 'Generar Entrenamiento';

  @override
  String get refresh => 'Actualizar';

  @override
  String get logout => 'Cerrar sesión';

  @override
  String get userDataRefreshed => 'Datos de usuario actualizados';

  @override
  String get editProfile => 'Editar Perfil';

  @override
  String get settings => 'Configuración';

  @override
  String get other => 'Otros';

  @override
  String get deleteGym => 'Eliminar Gimnasio';

  @override
  String deleteGymConfirmation(String name) {
    return '¿Eliminar \"$name\"?';
  }

  @override
  String get cancel => 'Cancelar';

  @override
  String get delete => 'Eliminar';

  @override
  String get logoutConfirmation => '¿Cerrar sesión?';

  @override
  String get deleteAccount => 'Eliminar Cuenta';

  @override
  String get deleteAccountConfirmation =>
      '¿Eliminar tu cuenta? No se puede deshacer.';

  @override
  String get accountDeletedSuccessfully => 'Cuenta eliminada exitosamente';

  @override
  String get failedToDeleteAccount => 'Error al eliminar la cuenta';

  @override
  String get failedToLoadGyms => 'Error al cargar gimnasios';

  @override
  String get gymAddedSuccessfully => 'Gimnasio agregado exitosamente';

  @override
  String get failedToAddGym => 'Error al agregar gimnasio';

  @override
  String get gymUpdatedSuccessfully => 'Gimnasio actualizado exitosamente';

  @override
  String get failedToUpdateGym => 'Error al actualizar gimnasio';

  @override
  String get gymDeletedSuccessfully => 'Gimnasio eliminado exitosamente';

  @override
  String get failedToDeleteGym => 'Error al eliminar gimnasio';

  @override
  String get birthdate => 'Fecha de nacimiento';

  @override
  String get gender => 'Género';

  @override
  String get language => 'Idioma';

  @override
  String get height => 'Altura';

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
  String get goals => 'Objetivos';

  @override
  String get injuries => 'Lesiones';

  @override
  String get limitations => 'Limitaciones';

  @override
  String get conditions => 'Condiciones';

  @override
  String get favorites => 'Favoritos';

  @override
  String get personalDetails => 'Datos Personales';

  @override
  String get healthAndGoals => 'Salud y Objetivos';

  @override
  String get exercises => 'Ejercicios';

  @override
  String get equipment => 'Equipamiento';

  @override
  String startedDate(String date) {
    return 'Inicio: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Año: $year';
  }

  @override
  String get myGyms => 'Gimnasios';

  @override
  String get addGym => 'Agregar Gimnasio';

  @override
  String get noGymsAddedYet => 'No hay gimnasios agregados';

  @override
  String get addYourFirstGym => 'Agrega Tu Primer Gimnasio';

  @override
  String get removeDefault => 'Quitar Predeterminado';

  @override
  String get setAsDefault => 'Establecer como Predeterminado';

  @override
  String get edit => 'Editar';

  @override
  String get quickActions => 'Acciones Rápidas';

  @override
  String get dangerZone => 'Zona de Peligro';

  @override
  String get completeYourProfile => 'Completa Tu Perfil';

  @override
  String get updateYourProfileInfo => 'Actualiza tu info a continuación.';

  @override
  String get pleaseCompleteProfile => 'Completa tu perfil. * = obligatorio.';

  @override
  String get firstName => 'Nombre';

  @override
  String get lastName => 'Apellido';

  @override
  String get birthDate => 'Fecha de Nacimiento';

  @override
  String get male => 'Masculino';

  @override
  String get female => 'Femenino';

  @override
  String get selectLanguage => 'Seleccionar idioma';

  @override
  String get heightCm => 'Altura (cm)';

  @override
  String get weightKg => 'Peso (kg)';

  @override
  String get required => 'Obligatorio';

  @override
  String get invalid => 'No válido';

  @override
  String get pleaseSelectBirthDate =>
      'Por favor selecciona tu fecha de nacimiento';

  @override
  String get pleaseAddAtLeastOneGoal => 'Por favor agrega al menos un objetivo';

  @override
  String get pleaseSelectLanguage => 'Por favor selecciona tu idioma';

  @override
  String get addAGoal => 'Agregar un objetivo';

  @override
  String get injuryDescription => 'Descripción de la lesión';

  @override
  String get year => 'Año';

  @override
  String get addALimitation => 'Agregar una limitación';

  @override
  String get addACondition => 'Agregar una condición';

  @override
  String get favoriteExercisesHint => 'ej. sentadillas, dominadas, correr';

  @override
  String get favoriteEquipmentHint => 'ej. mancuernas, barra, pesa rusa';

  @override
  String get saveChanges => 'Guardar Cambios';

  @override
  String get saveProfile => 'Guardar Perfil';

  @override
  String get optionalLeaveEmpty => '(Opcional)';

  @override
  String get optionalExercisesPrefer => '(Opcional)';

  @override
  String get optionalEquipmentPrefer => '(Opcional)';

  @override
  String get optionalWorkoutTypesPrefer => '(Opcional)';

  @override
  String get favoriteExercises => 'Ejercicios Favoritos';

  @override
  String get favoriteEquipment => 'Equipamiento Favorito';

  @override
  String get favoriteWorkoutTypes => 'Tipos de Entrenamiento Preferidos';

  @override
  String get workoutTypeStrength => 'Fuerza';

  @override
  String get workoutTypeStrengthDescription =>
      'Desarrolla fuerza máxima con cargas pesadas y descanso completo';

  @override
  String get workoutTypeSupersets => 'Superseries';

  @override
  String get workoutTypeSupersetsDescription =>
      'Combina músculos opuestos consecutivamente para un entrenamiento eficiente';

  @override
  String get workoutTypeCircuit => 'Circuito';

  @override
  String get workoutTypeCircuitDescription =>
      'Pasa por estaciones con mínimo descanso para acondicionamiento';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Cada minuto: completa las repeticiones y descansa hasta el siguiente minuto';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'Tantas rondas como sea posible dentro del tiempo límite';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Alterna ráfagas de alta intensidad con recuperación corta';

  @override
  String get workoutTypeForTime => 'For Time';

  @override
  String get workoutTypeForTimeDescription =>
      'Completa el entrenamiento lo más rápido posible';

  @override
  String get workoutTypeEndurance => 'Resistencia';

  @override
  String get workoutTypeEnduranceDescription =>
      'Esfuerzo sostenido a intensidad moderada para capacidad aeróbica';

  @override
  String get workoutTypeMobility => 'Movilidad';

  @override
  String get workoutTypeMobilityDescription =>
      'Mejora el rango de movimiento y la salud articular';

  @override
  String get methodologyOptional => 'Metodología (opcional)';

  @override
  String get trainingTypeOptional => 'Tipo de entrenamiento (opcional)';

  @override
  String get trainingTypeAuto => 'Auto';

  @override
  String get trainingTypeFreeWeights => 'Pesos libres';

  @override
  String get trainingTypeMachinesCables => 'Máquinas y cables';

  @override
  String get trainingTypeBodyweight => 'Peso corporal';

  @override
  String get trainingTypeBands => 'Bandas elásticas';

  @override
  String get trainingTypeSpecial => 'Otro / Especial';

  @override
  String get methodologyAuto => 'Auto';

  @override
  String get goalsOptional => 'Objetivos (opcional)';

  @override
  String get musclesOptional => 'Músculos (opcional)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Avanzado';

  @override
  String get failedToUpdateProfile => 'Error al actualizar el perfil';

  @override
  String get activity => 'Actividad';

  @override
  String get noTrainingsYet => 'No hay entrenamientos';

  @override
  String get generateFirstTraining =>
      'Crea tu primer entrenamiento desde Inicio';

  @override
  String get noTrainingAvailable => 'Sin entrenamientos. Genera uno.';

  @override
  String get availableTrainings => 'Entrenamientos disponibles';

  @override
  String get pastTrainings => 'Entrenamientos pasados';

  @override
  String get stale => 'Obsoleto';

  @override
  String get today => 'Hoy';

  @override
  String get yesterday => 'Ayer';

  @override
  String daysAgo(int count) {
    return 'hace ${count}d';
  }

  @override
  String get available => 'Disponible';

  @override
  String get completed => 'Completado';

  @override
  String get completedSingular => 'Completado';

  @override
  String get noPastTrainings => 'Aún no hay entrenamientos completados';

  @override
  String get copied => 'Copiado';

  @override
  String durationMin(int minutes) {
    return '$minutes min';
  }

  @override
  String durationHr(int hours) {
    return '$hours h';
  }

  @override
  String durationHrMin(int hours, int minutes) {
    return '$hours h $minutes min';
  }

  @override
  String get failedToLoadTrainings => 'Error al cargar entrenamientos';

  @override
  String get startTraining => 'Iniciar Entrenamiento';

  @override
  String get cloneTraining => 'Clonar Entrenamiento';

  @override
  String get addPartner => 'Agregar Compañero';

  @override
  String get shareWithUser => 'Compartir con Usuario';

  @override
  String get deleteTraining => 'Eliminar Entrenamiento';

  @override
  String get leaveTraining => 'Abandonar Entrenamiento';

  @override
  String get reportIssue => 'Reportar problema';

  @override
  String deleteTrainingConfirmation(String name) {
    return '¿Eliminar \"$name\"? No se puede deshacer.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return '¿Abandonar \"$name\"? Ya no lo verás.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return '¿Agregar a $userName como compañero a \"$trainingName\"?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return '¿Clonar \"$name\" a tus entrenamientos?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return '¿Compartir \"$trainingName\" con $userName?';
  }

  @override
  String get trainingDeletedSuccessfully =>
      'Entrenamiento eliminado exitosamente';

  @override
  String get failedToDeleteTraining => 'Error al eliminar el entrenamiento';

  @override
  String get leftTrainingSuccessfully =>
      'Entrenamiento abandonado exitosamente';

  @override
  String get partnerAddedSuccessfully => 'Compañero agregado exitosamente';

  @override
  String get failedToAddPartner => 'Error al agregar compañero';

  @override
  String get trainingSharedSuccessfully =>
      'Entrenamiento compartido exitosamente';

  @override
  String get failedToShareTraining => 'Error al compartir el entrenamiento';

  @override
  String get trainingCloned => 'Entrenamiento clonado';

  @override
  String get failedToCloneTraining => 'Error al clonar el entrenamiento';

  @override
  String get trainingMarkedAsComplete => 'Entrenamiento completado';

  @override
  String get failedToCompleteTraining => 'Error al completar el entrenamiento';

  @override
  String get feedback => 'Feedback';

  @override
  String get feedbackUpdated => 'Feedback actualizado';

  @override
  String get failedToUpdateFeedback => 'Error al actualizar el feedback';

  @override
  String get reportSubmitted => 'Reporte enviado';

  @override
  String get failedToSubmitReport => 'Error al enviar el reporte';

  @override
  String get shuffleExercise => 'Cambiar ejercicio';

  @override
  String get exerciseShuffled => 'Ejercicio cambiado';

  @override
  String get failedToShuffleExercise => 'Error al cambiar ejercicio';

  @override
  String get strategy => 'Estrategia';

  @override
  String get typeSelection => 'Selección de Tipo';

  @override
  String get progression => 'Progresión';

  @override
  String get constraints => 'Restricciones';

  @override
  String get researchApplied => 'Investigación Aplicada';

  @override
  String get targetMuscles => 'Músculos Objetivo';

  @override
  String get naming => 'Denominación';

  @override
  String get trainingRoutines => 'Entrenamiento';

  @override
  String get noEquipment => 'Sin equipamiento';

  @override
  String blockNumber(int number) {
    return 'Bloque $number';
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
    return '${seconds}s descanso';
  }

  @override
  String repsCount(int count) {
    return '$count repeticiones';
  }

  @override
  String weightKgValue(double value) {
    return '$value kg';
  }

  @override
  String get markAsComplete => 'Marcar como Completado';

  @override
  String get updateFeedback => 'Actualizar Feedback';

  @override
  String get references => 'Referencias';

  @override
  String get literature => 'Literatura';

  @override
  String get request => 'Request';

  @override
  String get describeIssue => 'Describe el problema...';

  @override
  String get submit => 'Enviar';

  @override
  String get close => 'Cerrar';

  @override
  String get add => 'Agregar';

  @override
  String get update => 'Actualizar';

  @override
  String get clone => 'Clonar';

  @override
  String get copySummary => 'Copiar resumen';

  @override
  String get summaryCopied => 'Resumen copiado al portapapeles';

  @override
  String get routineWarmup => 'Calentamiento';

  @override
  String get routineWork => 'Trabajo';

  @override
  String get routineCooldown => 'Enfriamiento';

  @override
  String get share => 'Compartir';

  @override
  String get leave => 'Abandonar';

  @override
  String get tapToStart => 'Toca para comenzar';

  @override
  String get tapWhenDone => 'Toca cuando termines';

  @override
  String get trainingCompleted => '¡Entrenamiento Completado!';

  @override
  String greatJobCompleting(String name) {
    return '¡Excelente trabajo completando $name';
  }

  @override
  String get done => 'Hecho';

  @override
  String get complete => 'Completar';

  @override
  String routineCounter(int current, int total) {
    return 'Rutina $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Bloque $current/$total';
  }

  @override
  String get exitTraining => '¿Salir del Entrenamiento?';

  @override
  String get whatWouldYouLikeToDo => '¿Qué hacer?';

  @override
  String get exit => 'Salir';

  @override
  String get continueTraining => 'Continuar';

  @override
  String get stop => 'Detener';

  @override
  String get stopTraining => '¿Detener Entrenamiento?';

  @override
  String get stopTrainingConfirm => 'Se perderá el progreso del temporizador.';

  @override
  String get failedToMarkComplete => 'Error al completar el entrenamiento';

  @override
  String get durationMinutes => 'Duración (minutos)';

  @override
  String get bodyweight => 'Peso corporal';

  @override
  String get gym => 'Gimnasio';

  @override
  String get custom => 'Otro';

  @override
  String get noEquipmentBodyweightOnly => 'Solo peso corporal';

  @override
  String get noGymsDefinedCreateOne => 'Sin gimnasios. Crea uno en el perfil.';

  @override
  String get selectAGym => 'Seleccionar un gimnasio';

  @override
  String get addEquipment => 'Agregar Equipamiento';

  @override
  String get addEquipmentAvailable => 'Agrega tu equipamiento disponible';

  @override
  String get includeWarmupCooldown => 'Incluir calentamiento y enfriamiento';

  @override
  String get equipmentPlaceholder => 'ej. Barra, Mancuernas';

  @override
  String get customPromptOptional => 'Prompt Personalizado (opcional)';

  @override
  String get defaultPrompt => 'Prompt predeterminado';

  @override
  String get defaultPromptHint =>
      'Indicaciones fijas añadidas a cada entrenamiento generado, p. ej. evitar saltos de alto impacto';

  @override
  String get useDefaultPrompt => 'Usar prompt del perfil';

  @override
  String get noProfilePromptSet =>
      'No hay prompt de perfil. Añade uno en tu perfil para activarlo.';

  @override
  String get focusOnUpperBody =>
      'ej. Enfocarse en la parte superior del cuerpo';

  @override
  String get trainingPartnersOptional => 'Partner';

  @override
  String get generatingTraining => 'Generando tu entrenamiento...';

  @override
  String get thisMayTakeAMoment => 'Esto puede tomar un momento';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Generación fallida, reintentando #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully =>
      '¡Entrenamiento generado exitosamente!';

  @override
  String get failedToGenerateTraining => 'Error al generar el entrenamiento';

  @override
  String get generationAlreadyInProgress =>
      'Ya se está generando un entrenamiento. Espera a que termine.';

  @override
  String get stillGenerating => 'Tu entrenamiento aún se está generando...';

  @override
  String get generate => 'Generar';

  @override
  String get generationStepAnalyzeRecovery =>
      'Analizando datos de recuperación...';

  @override
  String get generationStepReviewHistory =>
      'Revisando historial de entrenamientos...';

  @override
  String get generationStepCheckConstraints => 'Comprobando restricciones...';

  @override
  String get generationStepPickType => 'Eligiendo tipo de entrenamiento...';

  @override
  String get generationStepPickStrategy => 'Eligiendo estrategia...';

  @override
  String get generationStepSelectExercises => 'Seleccionando ejercicios...';

  @override
  String get generationStepProgramLoad =>
      'Programando series y repeticiones...';

  @override
  String get generationStepWriteCopy => 'Escribiendo detalles de la sesión...';

  @override
  String get generationStepStructure => 'Finalizando...';

  @override
  String get generationStepDeriveParams => 'Planificando tu sesión...';

  @override
  String get generationStepTargetMuscles => 'Eligiendo músculos objetivo...';

  @override
  String get editGym => 'Editar Gimnasio';

  @override
  String get gymName => 'Nombre del Gimnasio';

  @override
  String get gymNamePlaceholder => 'ej. Gimnasio Casa, McFit';

  @override
  String get availableWeights => 'Pesos Disponibles';

  @override
  String get availableWeightsHint =>
      'Configura las opciones de peso para los modificadores con peso en este gimnasio.';

  @override
  String get noEquipmentAddedYet => 'No se ha agregado equipamiento';

  @override
  String get pleaseEnterGymName => 'Por favor ingresa el nombre del gimnasio';

  @override
  String get addAllEquipment => 'Agregar Todo';

  @override
  String get failedToLoadEquipment => 'Error al cargar equipamiento';

  @override
  String get selectUser => 'Seleccionar Usuario';

  @override
  String get searchByName => 'Buscar por nombre';

  @override
  String get noUsersAvailable => 'No hay usuarios disponibles';

  @override
  String get noMatchingUsers => 'No hay usuarios coincidentes';

  @override
  String get noMatchingEquipment => 'No hay equipamiento coincidente';

  @override
  String get instructions => 'Instrucciones';

  @override
  String get howWasYourTraining => '¿Cómo estuvo tu entrenamiento?';

  @override
  String get anyAdditionalComments => '¿Algún comentario adicional?';

  @override
  String get actualDuration => 'Duración real (min)';

  @override
  String get performedValues => 'Valores realizados';

  @override
  String get notPerformed => 'No realizado';

  @override
  String get repsLabel => 'Repeticiones';

  @override
  String get durationSecondsLabel => 'Duración (s)';

  @override
  String get impossible => 'No puedo';

  @override
  String get tooHard => 'Muy difícil';

  @override
  String get ok => 'OK';

  @override
  String get easy => 'Fácil';

  @override
  String get tooEasy => 'Muy fácil';

  @override
  String get flag => 'Marcar';

  @override
  String get profile => 'Perfil';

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
    return 'Siguiente: $name';
  }

  @override
  String get rest => 'Descanso';

  @override
  String get upcoming => 'Próximos';

  @override
  String get yourProgress => 'Tu progreso';

  @override
  String trainingsCompleted(int count) {
    return '$count entrenamientos completados';
  }

  @override
  String get completedTrainings => 'entrenamientos completados';

  @override
  String get partneredTrainings => 'entrenamientos en pareja';

  @override
  String get muscleActivity => 'Actividad muscular';

  @override
  String get failedToLoadProgress => 'No se pudo cargar el progreso';

  @override
  String get noProgressYet => 'Completa entrenamientos para ver tu progreso';

  @override
  String get calibration => 'Calibración';

  @override
  String get calibrationAutoOnlyHint =>
      'Durante la calibración, solo está disponible la generación automática de entrenamientos — aún puedes añadir un compañero, cambiar la duración o elegir tu gimnasio y equipamiento';

  @override
  String get calibrationGlobal => 'Global';

  @override
  String get calibrationNeeded =>
      'Completa tu primer entrenamiento para que Vigor calibre las recomendaciones a tu nivel';

  @override
  String get calibrationDescription =>
      'Durante la calibración, la plataforma recopila datos de tus comentarios para hacer una evaluación inicial de tu estado físico y nivel';

  @override
  String get calibrationInProgress =>
      'Tus entrenamientos se vuelven más inteligentes con cada sesión';

  @override
  String get calibrationTrainingNote =>
      'Este entrenamiento puede no coincidir completamente con tus objetivos — el sistema aún está aprendiendo tu nivel y prioriza la variedad de movimientos para construir un perfil completo';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total grupos musculares calibrados';
  }

  @override
  String get capabilities => 'Capacidades';

  @override
  String get muscleHeatMap => 'Mapa de Calor Muscular';

  @override
  String get heatResting => 'En reposo';

  @override
  String get heatRecovered => 'Recuperado';

  @override
  String get heatActive => 'Activo';

  @override
  String get heatWarm => 'Caliente';

  @override
  String get heatHot => 'Intenso';

  @override
  String get noTrainingsCompletedYet => 'Empieza a entrenar para ver algo aquí';

  @override
  String get theme => 'Tema';

  @override
  String get themeAuto => 'Auto';

  @override
  String get themeLight => 'Claro';

  @override
  String get themeDark => 'Oscuro';

  @override
  String get themeAutoDescription => 'Seguir configuración del sistema';

  @override
  String get appearance => 'Apariencia';

  @override
  String get trainingDefaults => 'Predeterminados';

  @override
  String get defaultDuration => 'Duración del Entrenamiento';

  @override
  String get warmupCooldown => 'Calentamiento y enfriamiento';

  @override
  String get timer => 'Temporizador';

  @override
  String get intervalJingle => 'Silbato al cambio de intervalo';

  @override
  String get duckOtherAudio => 'Bajar otro audio';

  @override
  String get duckOtherAudioDescription =>
      'Reduce el volumen de música y otras apps durante el silbato';

  @override
  String get liveTimerNotification => 'Notificación de temporizador en vivo';

  @override
  String get liveTimerNotificationDescription =>
      'Muestra el tiempo transcurrido y controles en la barra de estado durante el entrenamiento';

  @override
  String get goalHypertrophy => 'Desarrollo Muscular';

  @override
  String get goalHypertrophyDescription =>
      'Aumenta el tamaño muscular con entrenamiento de resistencia';

  @override
  String get goalFatLoss => 'Pérdida de Grasa';

  @override
  String get goalFatLossDescription =>
      'Quema calorías y reduce grasa corporal con entrenamientos intensos';

  @override
  String get goalToning => 'Tonificación';

  @override
  String get goalToningDescription =>
      'Desarrolla músculos definidos y una apariencia atlética';

  @override
  String get goalPosture => 'Postura';

  @override
  String get goalPostureDescription =>
      'Fortalece espalda y core para mejor alineación';

  @override
  String get goalRehabilitation => 'Rehabilitación';

  @override
  String get goalRehabilitationDescription =>
      'Ejercicios seguros y controlados para recuperación de lesiones';

  @override
  String get goalWellness => 'Bienestar';

  @override
  String get goalWellnessDescription =>
      'Entrenamientos equilibrados para salud y alivio del estrés';

  @override
  String get goalFlexibility => 'Flexibilidad';

  @override
  String get goalFlexibilityDescription =>
      'Mejora el rango de movimiento con estiramientos y movilidad';

  @override
  String get goalSports => 'Rendimiento Deportivo';

  @override
  String get goalSportsDescription =>
      'Mejora la capacidad atlética con entrenamiento de potencia y agilidad';

  @override
  String get lastSevenDays => 'Últimos 7 días';

  @override
  String get trainingPlan => 'Plan de Entrenamiento';

  @override
  String get sessionsPerWeek => 'Sesiones por semana';

  @override
  String get sessionDuration => 'Duración de sesión';

  @override
  String get preferredTime => 'Horario preferido';

  @override
  String get recommendedTime => 'Horario recomendado';

  @override
  String get methodologyMix => 'Mezcla de metodologías';

  @override
  String get pastWeeks => 'Semanas anteriores';

  @override
  String get weeklyTarget => 'Objetivo Semanal';

  @override
  String daysLeft(int count) {
    return '$count días restantes';
  }

  @override
  String get recommended => 'Recomendado';

  @override
  String get duration => 'Duración';

  @override
  String get familyHorizontalPush => 'Empuje';

  @override
  String get familyHorizontalPull => 'Tirón';

  @override
  String get familyVerticalPush => 'Press vertical';

  @override
  String get familyVerticalPull => 'Dominada';

  @override
  String get familySquat => 'Sentadilla';

  @override
  String get familyHinge => 'Bisagra';

  @override
  String get familyCore => 'Core';

  @override
  String get familyCarry => 'Acarreo';

  @override
  String get familyCardio => 'Cardio';

  @override
  String get familyMobility => 'Movilidad';

  @override
  String get familyBalance => 'Equilibrio';

  @override
  String get trainingQuality => '¿Qué te pareció este entrenamiento?';

  @override
  String get trainingQualityHint =>
      'Nos ayuda a evaluar la calidad del entrenamiento generado';

  @override
  String get qualityReasonHint => '¿Qué podría mejorar?';

  @override
  String get good => 'Bueno';

  @override
  String get bad => 'Malo';

  @override
  String get loadingMsg1 => 'Analizando tu perfil...';

  @override
  String get loadingMsg2 => 'Seleccionando ejercicios...';

  @override
  String get loadingMsg3 => 'Construyendo tu rutina...';

  @override
  String get loadingMsg4 => 'Calculando volumen de entrenamiento...';

  @override
  String get loadingMsg5 => 'Optimizando intervalos de descanso...';

  @override
  String get loadingMsg6 => 'Consultando investigaciones...';

  @override
  String get loadingMsg7 => 'Equilibrando grupos musculares...';

  @override
  String get loadingMsg8 => 'Diseñando ruta de progresión...';

  @override
  String get loadingMsg9 => 'Ajustando la intensidad...';

  @override
  String get loadingMsg10 => 'Revisando patrones de movimiento...';

  @override
  String get loadingMsg11 => 'Evaluando necesidades de recuperación...';

  @override
  String get loadingMsg12 => 'Eligiendo variantes de ejercicio...';

  @override
  String get loadingMsg13 => 'Estructurando bloques de trabajo...';

  @override
  String get loadingMsg14 => 'Definiendo intervalos de trabajo...';

  @override
  String get loadingMsg15 => 'Aplicando ciencia del ejercicio...';

  @override
  String get loadingMsg16 => 'Diseñando calentamiento...';

  @override
  String get loadingMsg18 => 'Evaluando distribución de carga...';

  @override
  String get loadingMsg19 => 'Personalizando tu sesión...';

  @override
  String get loadingMsg20 => 'Casi listo...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Optimizando para $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Adaptando según tus lesiones...';

  @override
  String get loadingMsgFavorites => 'Priorizando tus ejercicios favoritos...';

  @override
  String get loadingMsgConditions => 'Adaptando a tus condiciones...';

  @override
  String loadingMsgMethodology(String methodology) {
    return 'Diseñando sesión de $methodology...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Entrenando con $type...';
  }

  @override
  String get loadingMsgPartners => 'Coordinando entrenamiento en pareja...';

  @override
  String loadingMsgGym(String gym) {
    return 'Cargando equipamiento de $gym...';
  }

  @override
  String get loadingMsgHistory => 'Analizando tus sesiones recientes...';

  @override
  String get loadingRetryMsg1 => 'hmm, no salió bien — reintentando';

  @override
  String get loadingRetryMsg2 => 'déjame intentar de nuevo...';

  @override
  String get loadingRetryMsg3 => 'no del todo — otro intento';

  @override
  String get loadingRetryMsg4 => 'un intento más, un momento';

  @override
  String get loadingRetryMsg5 => 'oops, recalibrando...';

  @override
  String get loadingRetryMsg6 => 'casi lo tenía — otra vez';

  @override
  String nSelected(int count) {
    return '$count seleccionados';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return '¿Eliminar $count entrenamientos?';
  }

  @override
  String get trainingsDeletedSuccessfully =>
      'Entrenamientos eliminados correctamente';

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
  String get pendingFeedbacks => 'Feedbacks pendientes';

  @override
  String get pendingFeedbacksDescription =>
      'Algunos de tus entrenamientos están marcados como completados pero no tienen tu feedback. El feedback ayuda a mejorar las recomendaciones para tus futuros entrenamientos.';

  @override
  String get equipmentPartner => 'Compañero';

  @override
  String get equipmentBalanceBoard => 'Tabla de Equilibrio';

  @override
  String get equipmentBand => 'Banda Elástica';

  @override
  String get equipmentBarbell => 'Barra';

  @override
  String get equipmentBench => 'Banco';

  @override
  String get equipmentBox => 'Cajón';

  @override
  String get equipmentBosuBall => 'Bosu Ball';

  @override
  String get equipmentCable => 'Polea';

  @override
  String get equipmentDipStation => 'Estación de Fondos';

  @override
  String get equipmentDumbbell => 'Mancuerna';

  @override
  String get equipmentEllipticalMachine => 'Elíptica';

  @override
  String get equipmentEzBarbell => 'Barra EZ';

  @override
  String get equipmentHammer => 'Martillo';

  @override
  String get equipmentKettlebell => 'Kettlebell';

  @override
  String get equipmentMedicineBall => 'Balón Medicinal';

  @override
  String get equipmentOlympicBarbell => 'Barra Olímpica';

  @override
  String get equipmentPullUpBar => 'Barra de Dominadas';

  @override
  String get equipmentResistanceBand => 'Banda de Resistencia';

  @override
  String get equipmentRings => 'Anillas';

  @override
  String get equipmentRoller => 'Rodillo';

  @override
  String get equipmentRope => 'Cuerda';

  @override
  String get equipmentRowingMachine => 'Máquina de Remo';

  @override
  String get equipmentSkiergMachine => 'Máquina de Esquí';

  @override
  String get equipmentSmithMachine => 'Máquina Smith';

  @override
  String get equipmentStabilityBall => 'Pelota Suiza';

  @override
  String get equipmentStationaryBike => 'Bicicleta Estática';

  @override
  String get equipmentStepmillMachine => 'Escalera Infinita';

  @override
  String get equipmentTire => 'Neumático';

  @override
  String get equipmentTreadmill => 'Cinta de Correr';

  @override
  String get equipmentTrapBar => 'Barra Hexagonal';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Ergómetro de Brazos';

  @override
  String get equipmentWheelRoller => 'Rueda Abdominal';

  @override
  String get muscleChest => 'Pecho';

  @override
  String get muscleBack => 'Espalda';

  @override
  String get muscleShoulders => 'Hombros';

  @override
  String get muscleArms => 'Brazos';

  @override
  String get muscleCore => 'Core';

  @override
  String get muscleGlutes => 'Glúteos';

  @override
  String get muscleLegs => 'Piernas';

  @override
  String get modifierWeightedVest => 'Chaleco Lastrado';

  @override
  String get modifierParallettes => 'Paralelas Bajas';

  @override
  String get modifierAnkleWeights => 'Pesas de Tobillo';

  @override
  String get modifierDipBelt => 'Cinturón de Lastre';

  @override
  String get modifierPushUpBars => 'Barras para Flexiones';

  @override
  String get modifierResistanceBands => 'Bandas de Resistencia';

  @override
  String get modifierWeight => 'Peso';

  @override
  String get modifierWristWeights => 'Pesas de muñeca';

  @override
  String get healthData => 'Datos de salud';

  @override
  String get healthConnected => 'Conectado';

  @override
  String get healthSynchronizing => 'Sincronizando...';

  @override
  String get healthSynchronized => 'Sincronizado';

  @override
  String get healthSynchronize => 'Sincronizar ahora';

  @override
  String get healthNotConnected => 'No conectado';

  @override
  String get healthNativeOnly => 'Disponible en iOS y Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Creando tus referencias personales ($days/14 días)';
  }

  @override
  String get healthSyncNoData =>
      'No se encontraron datos de salud en el dispositivo';

  @override
  String get healthSyncFailed => 'Sync failed';

  @override
  String healthSyncFailedDetail(String error) {
    return 'Data read from device but upload failed: $error';
  }

  @override
  String get healthSyncTypeFull => 'Completa';

  @override
  String get healthSyncTypeIncremental => 'Incremental';

  @override
  String healthSourceData(int metrics, int sessions) {
    return '$metrics métricas · $sessions sesiones';
  }

  @override
  String get healthBackend => 'Backend';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days días · $sessions sesiones';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Desconectar y eliminar datos';

  @override
  String get healthDisconnectConfirmation =>
      '¿Desconectar datos de salud? Todos los datos sincronizados serán eliminados. Esta acción no se puede deshacer.';

  @override
  String get healthDisconnectedSuccessfully => 'Datos de salud desconectados';

  @override
  String get failedToDisconnectHealth =>
      'No se pudieron desconectar los datos de salud';

  @override
  String get healthConnect => 'Conectar';

  @override
  String get healthMetrics => 'Datos de Salud';

  @override
  String get healthAdjustment => 'Ajuste de salud';

  @override
  String get healthPermissionsTitle => 'Conecta tu wearable';

  @override
  String get healthPermissionsDescription =>
      'Vigor lee tus datos de salud para personalizar tus entrenamientos. Mejores datos de sueño, recuperación y actividad significan recomendaciones más inteligentes.';

  @override
  String get healthPermissionsReadOnly =>
      'Altura y peso sincronizados con Salud';

  @override
  String get healthPermissionsSleep => 'Duración y fases del sueño';

  @override
  String get healthPermissionsHrv =>
      'Variabilidad de la frecuencia cardíaca (HRV)';

  @override
  String get healthPermissionsRhr => 'Frecuencia cardíaca en reposo';

  @override
  String get healthPermissionsSteps => 'Pasos diarios';

  @override
  String get healthPermissionsWorkouts =>
      'Sesiones de entrenamiento y frecuencia cardíaca';

  @override
  String get healthPermissionsGrant => 'Conectar datos de salud';

  @override
  String get healthPermissionsSkip => 'Ahora no';

  @override
  String get healthPermissionsGranted => 'Datos de salud conectados';

  @override
  String get healthPermissionsDenied => 'Los permisos no fueron otorgados';

  @override
  String get healthOnboardingTitle => 'Conecta tu wearable';

  @override
  String get healthOnboardingDescription =>
      'Conecta tus datos de salud y Vigor adaptará tu entrenamiento a cómo duermes, te recuperas y te mueves.';

  @override
  String get healthOnboardingConnect => 'Conectar';

  @override
  String get healthOnboardingDismiss => 'Quizás después';

  @override
  String get readinessTitle => 'Forma de hoy';

  @override
  String get readinessGreen => '¡Entrena hoy!';

  @override
  String get readinessYellow => 'Hoy tómatelo suave';

  @override
  String get readinessRed => 'Descansa, estás sin energía';

  @override
  String get readinessWellDone => '¡Bien hecho hoy!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Bien hecho: ya has entrenado hoy y la recuperación es sólida.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Bien hecho: ya has entrenado hoy. La recuperación aún no está completa.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Bien hecho: ya has entrenado hoy. La recuperación es baja, ahora descansa.';

  @override
  String get readinessMetricSleep => 'Sueño';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'FC en reposo';

  @override
  String get readinessMetricBaseline => 'Referencia';

  @override
  String get readinessMetricAvg7Days => 'Media 7 días';

  @override
  String get readinessMetricLoad => 'Carga reciente';

  @override
  String get readinessLoadVigor => 'Sesiones Vigor';

  @override
  String get readinessLoadExternal => 'Actividades externas';

  @override
  String get readinessLast3Days => 'Últimos 3 días';

  @override
  String get readinessLast7Days => 'Últimos 7 días';

  @override
  String get readinessSummaryGreen =>
      'Estás listo para entrenar hoy: la recuperación es sólida.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'Estás listo para entrenar hoy, aunque $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Tómalo con calma hoy: la recuperación no está completa.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Tómalo con calma hoy: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Mejor descansar hoy: la recuperación no es suficiente.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Mejor descansar hoy: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'el sueño fue un poco corto';

  @override
  String get readinessDriverSleepStrong => 'dormiste mal';

  @override
  String get readinessDriverHrvMild =>
      'la variabilidad cardíaca está un poco baja';

  @override
  String get readinessDriverHrvStrong => 'la variabilidad cardíaca está baja';

  @override
  String get readinessDriverRhrMild =>
      'la frecuencia cardíaca en reposo está un poco alta';

  @override
  String get readinessDriverRhrStrong =>
      'la frecuencia cardíaca en reposo está alta';

  @override
  String get readinessDriverLoad => 'la carga de los últimos días fue exigente';

  @override
  String get healthInstallHcTitle => 'Health Connect requerido';

  @override
  String get healthInstallHcDescription =>
      'Health Connect es necesario para sincronizar los datos de tu wearable. Instálalo desde Play Store.';

  @override
  String get healthInstallHc => 'Instalar Health Connect';

  @override
  String get heartRate => 'Frecuencia cardíaca';

  @override
  String get avgHr => 'FC media';

  @override
  String get maxHr => 'FC máx';

  @override
  String get bpm => 'lpm';

  @override
  String get hrZones => 'Zonas FC';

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
  String get healthDailySleep => 'Sueño';

  @override
  String get healthDailyRestingHr => 'FC en reposo';

  @override
  String get healthDailyHrv => 'HRV';

  @override
  String get healthDailySteps => 'Pasos';

  @override
  String get healthDailyCalories => 'Calorías';

  @override
  String get healthDailyNoData => 'Sin datos de salud';

  @override
  String get externalWorkout => 'Entrenamiento externo';

  @override
  String get exerciseTypeRunning => 'Carrera';

  @override
  String get exerciseTypeWalking => 'Caminata';

  @override
  String get exerciseTypeBiking => 'Ciclismo';

  @override
  String get exerciseTypeYoga => 'Yoga';

  @override
  String get exerciseTypeSwimming => 'Natación';

  @override
  String get exerciseTypeHiking => 'Senderismo';

  @override
  String get exerciseTypeStrengthTraining => 'Entrenamiento de fuerza';

  @override
  String get exerciseTypeFunctionalStrengthTraining =>
      'Entrenamiento funcional';

  @override
  String get exerciseTypeTraditionalStrengthTraining =>
      'Entrenamiento de fuerza';

  @override
  String get exerciseTypeRunningTreadmill => 'Cinta de correr';

  @override
  String get exerciseTypeBikingStationary => 'Bicicleta estática';

  @override
  String get exerciseTypeWalkingTreadmill => 'Caminata en cinta';

  @override
  String get exerciseTypeRowing => 'Remo';

  @override
  String get exerciseTypePilates => 'Pilates';

  @override
  String get exerciseTypeDancing => 'Baile';

  @override
  String get exerciseTypeElliptical => 'Elíptica';

  @override
  String get exerciseTypeStairClimbing => 'Escaleras';

  @override
  String get exerciseTypeOther => 'Entrenamiento';

  @override
  String get appLogs => 'Registros de la app';

  @override
  String get viewLogs => 'Ver registros';

  @override
  String get exportLogs => 'Exportar registros';

  @override
  String get clearLogs => 'Borrar registros';

  @override
  String get noLogsYet => 'Sin registros aún';

  @override
  String get logsCleared => 'Registros borrados';

  @override
  String logEntries(int count) {
    return '$count entradas de registro';
  }

  @override
  String get generateSession => 'Generar Sesión';

  @override
  String get flowSession => 'Sesión Flow';

  @override
  String get flowSessionDescription =>
      'Yoga, estiramientos y movilidad para recuperación y bienestar';

  @override
  String get loadingMsgFlow1 =>
      'Identificando los músculos entrenados recientemente...';

  @override
  String get loadingMsgFlow2 => 'Diseñando tu flujo de recuperación...';

  @override
  String get loadingMsgFlow3 => 'Seleccionando posturas para tu movilidad...';

  @override
  String get loadingMsgFlow4 =>
      'Verificando movimientos seguros para lesiones...';

  @override
  String get loadingMsgFlow5 =>
      'Creando tu secuencia de movimiento consciente...';

  @override
  String get noFlowSessionsYet => 'Aún no hay sesiones flow';

  @override
  String get generateFirstFlow =>
      'Genera tu primera sesión flow para empezar a recuperarte y estirarte.';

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
  String get trajectory => 'Trayectoria';

  @override
  String get refine => 'Refinar';

  @override
  String get refineDescription =>
      'Describe qué cambiar. Todo lo demás queda igual.';

  @override
  String get refinePromptHint =>
      'p. ej., Sustituye las sentadillas por dominadas, hazlo más corto';

  @override
  String get aiUnavailableDuringCalibration =>
      'Aún no disponible: las funciones de IA se desbloquean al completar la calibración';

  @override
  String get failedToRefineTraining => 'No se pudo refinar el entrenamiento';

  @override
  String get stack => 'Pila';

  @override
  String get parentTraining => 'Entrenamiento padre';

  @override
  String get childTraining => 'Entrenamiento hijo';

  @override
  String get gymPrompt => 'Prompt del gimnasio';

  @override
  String get gymPromptHint =>
      'Indicaciones fijas para este gimnasio, p. ej. empezar con 5 minutos en la cinta';

  @override
  String get useGymPrompt => 'Usar prompt del gimnasio';

  @override
  String get muscleChallengeTitle => '¿Cuánto trabajó cada músculo?';

  @override
  String get muscleChallengeBarely => 'Poco';

  @override
  String get muscleChallengeRight => 'Justo';

  @override
  String get muscleChallengeLimit => 'Al límite';

  @override
  String get jointPainTitle => '¿Algo te dolió?';

  @override
  String get stillSoreTitle => '¿Todavía con agujetas de la última sesión?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Control final no superado: $reason. Reinicio desde $node (intento $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'un riesgo señalado no está mitigado en el programa';

  @override
  String get finalizationReasonAdherence =>
      'falta un elemento explícito de tu solicitud o está contradicho';

  @override
  String get finalizationReasonCopyTruth =>
      'la descripción afirma algo que el programa no contiene';

  @override
  String get finalizationReasonCoherence =>
      'la estructura de la sesión es incoherente';

  @override
  String get finalizationReasonGate =>
      'el programa incumple una restricción estricta (equipo, exclusión o contraindicación)';

  @override
  String get generationNodeDeriveParams => 'planificación de la solicitud';

  @override
  String get generationNodeAnalyzeRecovery => 'análisis de recuperación';

  @override
  String get generationNodeReviewHistory => 'revisión del historial';

  @override
  String get generationNodeCheckConstraints => 'comprobación de restricciones';

  @override
  String get generationNodePickType => 'elección de tipo';

  @override
  String get generationNodePickStrategy => 'elección de estrategia';

  @override
  String get generationNodeTargetMuscles => 'selección de músculos';

  @override
  String get generationNodeSelectExercises => 'selección de ejercicios';

  @override
  String get generationNodeProgramLoad => 'programación de carga';

  @override
  String get generationNodeWriteCopy => 'descripción de la sesión';

  @override
  String get sessionModeMobility => 'Movilidad';

  @override
  String get signInWithEmail => 'Iniciar sesión con correo';

  @override
  String get createAccount => 'Crear cuenta';

  @override
  String get haveAuthLink => 'Tengo un enlace de un correo';

  @override
  String get emailLabel => 'Correo electrónico';

  @override
  String get passwordLabel => 'Contraseña';

  @override
  String get confirmPasswordLabel => 'Confirmar contraseña';

  @override
  String get currentPasswordLabel => 'Contraseña actual';

  @override
  String get newPasswordLabel => 'Nueva contraseña';

  @override
  String get signInAction => 'Iniciar sesión';

  @override
  String get forgotPassword => '¿Olvidaste tu contraseña?';

  @override
  String get invalidCredentials => 'Correo o contraseña no reconocidos.';

  @override
  String get passwordLengthRule => 'Usa de 12 a 128 caracteres.';

  @override
  String get passwordMismatch => 'Las contraseñas no coinciden.';

  @override
  String get passwordEqualsEmail =>
      'La contraseña debe diferir del nombre del correo.';

  @override
  String get invalidEmail => 'Introduce un correo válido.';

  @override
  String get checkMailTitle => 'Revisa tu correo';

  @override
  String get checkMailBody =>
      'Si la dirección puede recibir correo, un mensaje está en camino. Abre el enlace para continuar.';

  @override
  String get resendEmail => 'Enviar de nuevo';

  @override
  String get resendSent =>
      'Solicitud enviada. Espera unos minutos antes de pedirlo otra vez.';

  @override
  String get resetPasswordTitle => 'Restablecer contraseña';

  @override
  String get sendResetLink => 'Enviar enlace de restablecimiento';

  @override
  String get backToSignIn => 'Volver al inicio de sesión';

  @override
  String get verifyEmailTitle => 'Verifica tu correo';

  @override
  String get verifyEmailBody =>
      'Toca el botón para confirmar esta dirección y terminar de crear tu cuenta.';

  @override
  String get verifyEmailAction => 'Verificar correo';

  @override
  String get verifyEmailDone =>
      'Correo verificado. Inicia sesión para continuar.';

  @override
  String get alreadyRegisteredNotice =>
      'Esta dirección ya tiene una cuenta. Inicia sesión.';

  @override
  String get resetLinkBody =>
      'Elige una nueva contraseña. Se cerrarán todas las sesiones.';

  @override
  String get resetPasswordAction => 'Establecer nueva contraseña';

  @override
  String get resetPasswordDone =>
      'Contraseña actualizada. Inicia sesión con la nueva contraseña.';

  @override
  String get authLinkInvalid =>
      'Este enlace no es válido o ha caducado. Solicita uno nuevo.';

  @override
  String get pasteLinkTitle => 'Pegar el enlace';

  @override
  String get pasteLinkHint => 'Enlace del correo';

  @override
  String get pasteLinkAction => 'Abrir enlace';

  @override
  String get pasteLinkInvalid => 'No parece un enlace de correo de Vigor.';

  @override
  String get showPassword => 'Mostrar contraseña';

  @override
  String get hidePassword => 'Ocultar contraseña';

  @override
  String get accountSection => 'Cuenta';

  @override
  String get signInMethods => 'Métodos de inicio de sesión';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'Correo y contraseña';

  @override
  String get verifiedLabel => 'Verificado';

  @override
  String get noPasswordSet => 'Sin contraseña';

  @override
  String get passwordSet => 'Contraseña definida';

  @override
  String get setPasswordAction => 'Establecer contraseña';

  @override
  String get changePasswordAction => 'Cambiar contraseña';

  @override
  String get linkGoogleAction => 'Vincular Google';

  @override
  String get googleLinked => 'Google vinculado.';

  @override
  String get linkDifferentEmailTitle => 'Dirección de correo diferente';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'La cuenta de Google usa $googleEmail y esta cuenta usa $accountEmail. ¿Vincularla igualmente?';
  }

  @override
  String get linkGoogleConflict =>
      'Esa cuenta de Google está vinculada a otra cuenta.';

  @override
  String get freshSignInRequired =>
      'Inicia sesión de nuevo y establece tu contraseña enseguida.';

  @override
  String get passwordUpdated => 'Contraseña actualizada.';

  @override
  String get genericAuthError => 'Algo salió mal. Inténtalo de nuevo.';

  @override
  String get registrationsDisabled =>
      'El registro está cerrado. Inicia sesión con una cuenta existente.';

  @override
  String get identitiesLoadError =>
      'No se pudieron cargar los métodos de inicio de sesión.';

  @override
  String get retryAction => 'Reintentar';

  @override
  String get linkGoogleConfirmAction => 'Vincular igualmente';

  @override
  String get overrideValues => 'Editar valores realizados';

  @override
  String get revertOverride => 'Revertir';

  @override
  String get revertAllOverrides => 'Revertir todo';

  @override
  String get ratingRefersToProposed =>
      'Valora la dosis propuesta inicialmente, no la realizada.';

  @override
  String proposedDose(String dose) {
    return 'Propuesta: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Realizada: $dose';
  }

  @override
  String get plansTitle => 'Planes del entrenador';

  @override
  String get addPlan => 'Añadir plan';

  @override
  String get noPlansYet => 'Aún no hay planes';

  @override
  String get planArchived => 'Archivado';

  @override
  String get planArchive => 'Archivar';

  @override
  String get planUnarchive => 'Restaurar';

  @override
  String planNextDay(String label) {
    return 'Siguiente: $label';
  }

  @override
  String planDaysCount(int count) {
    return '$count días';
  }

  @override
  String get planBuilderTitle => 'Nuevo plan';

  @override
  String get planEditTitle => 'Editar plan';

  @override
  String get planName => 'Nombre del plan';

  @override
  String get planNamePlaceholder => 'p. ej. Bloque de fuerza A';

  @override
  String get planAddDay => 'Añadir día';

  @override
  String get planRemoveDay => 'Eliminar día';

  @override
  String get planDayLabel => 'Etiqueta del día';

  @override
  String get planDayLabelPlaceholder => 'p. ej. Pierna';

  @override
  String get planWorkArea => 'Trabajo';

  @override
  String get planAddWorkSection => 'Añadir sección de trabajo';

  @override
  String get planWorkSectionLabel => 'Etiqueta de sección (opcional)';

  @override
  String get planAddBlock => 'Añadir bloque';

  @override
  String get planBlockRepeats => 'Repeticiones del bloque';

  @override
  String get planBlockRestSeconds =>
      'Descanso entre repeticiones (s, opcional)';

  @override
  String get planAddExercise => 'Añadir ejercicio';

  @override
  String get planAddAlternative => 'Añadir alternativa (O)';

  @override
  String get planAlternativeOr => 'o';

  @override
  String get planRemove => 'Eliminar';

  @override
  String get planWeightOptional => 'Peso prescrito (kg, opcional)';

  @override
  String get planRestOptionalSeconds =>
      'Descanso tras el ejercicio (s, opcional)';

  @override
  String get planRecapTitle => 'Resumen del plan';

  @override
  String get planRecapEdit => 'Volver a editar';

  @override
  String get planConfirmSave => 'Confirmar y guardar';

  @override
  String get planSaved => 'Plan guardado';

  @override
  String get planSaveFailed => 'No se pudo guardar el plan';

  @override
  String get planValidationName => 'Pon un nombre al plan';

  @override
  String get planValidationDayEmpty => 'Cada día necesita al menos un bloque';

  @override
  String get planValidationBlockEmpty =>
      'Cada bloque necesita al menos un ejercicio';

  @override
  String get planValidationDose =>
      'Define repeticiones o duración para cada ejercicio';

  @override
  String get planRestByVigor => 'Descanso definido por Vigor';

  @override
  String get planMode => 'Plan';

  @override
  String get planSelectPlan => 'Plan del entrenador';

  @override
  String get planNoPlansAvailable =>
      'No hay planes activos. Crea uno en tu perfil.';

  @override
  String get planSelectDay => 'Día';

  @override
  String planProposedDay(String label) {
    return 'Propuesto: $label';
  }

  @override
  String get planPostponeTitle => '¿Posponer este día del plan?';

  @override
  String planPostponeMessage(int score) {
    return 'La preparación es baja ($score). El día del plan sigue en cola: hoy prueba una sesión personalizada o movilidad.';
  }

  @override
  String get planPostponeCustom => 'Sesión personalizada';

  @override
  String get planPostponeMobility => 'Movilidad';

  @override
  String get planDeviationsTitle => 'Desviaciones del plan';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise sustituido por $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise omitido';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise cambiado por $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Equipamiento no disponible';

  @override
  String get planDeviationReasonSafety => 'Seguridad';

  @override
  String get swapExercise => 'Cambiar ejercicio';

  @override
  String get revertSwap => 'Deshacer el cambio';

  @override
  String proposedExercise(String exercise) {
    return 'Propuesto: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Cambio en la valoración';

  @override
  String get methodologyPlan => 'Plan del entrenador';

  @override
  String get planCatalogEmpty => 'Ningún ejercicio coincide con tu búsqueda';

  @override
  String get planCatalogLoadFailed =>
      'No se pudo cargar el catálogo de ejercicios';

  @override
  String get planEmptyArea => 'Vacío';

  @override
  String get planMoveUp => 'Subir';

  @override
  String get planMoveDown => 'Bajar';

  @override
  String get planArchivedSuccessfully => 'Plan archivado';

  @override
  String get planUnarchivedSuccessfully => 'Plan restaurado';

  @override
  String get planImport => 'Importar plan';

  @override
  String get planImportedSuccessfully => 'Plan importado';

  @override
  String get planImportFailed => 'Error al importar el plan';

  @override
  String get planShareFailed => 'Error al compartir el plan';
}
