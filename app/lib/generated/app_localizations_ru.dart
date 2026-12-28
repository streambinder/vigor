// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Russian (`ru`).
class AppLocalizationsRu extends AppLocalizations {
  AppLocalizationsRu([String locale = 'ru']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Главная';

  @override
  String get navActivity => 'Активность';

  @override
  String get navProfile => 'Профиль';

  @override
  String get storageErrorTitle => 'Vigor - Ошибка хранилища';

  @override
  String get storageUnavailable => 'Хранилище недоступно';

  @override
  String get storageErrorMessage =>
      'Требуется безопасное хранилище. Проверьте настройки.';

  @override
  String get signInWithGoogle => 'Войти через Google';

  @override
  String get signingIn => 'Вход...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Не удалось инициализировать Google Sign In';

  @override
  String signInError(String message) {
    return 'Ошибка входа: $message';
  }

  @override
  String get googleSignInFailed => 'Ошибка входа через Google';

  @override
  String get failedToGetAuthToken => 'Не удалось получить токен аутентификации';

  @override
  String errorProcessingSignIn(String message) {
    return 'Ошибка обработки входа: $message';
  }

  @override
  String get googleSignInInitializing =>
      'Google Sign In всё ещё инициализируется...';

  @override
  String get readyToTrain => 'Готовы тренироваться?';

  @override
  String get generateTrainingDescription => 'Создайте тренировку под ваши цели';

  @override
  String get generateTraining => 'Создать Тренировку';

  @override
  String get refresh => 'Обновить';

  @override
  String get logout => 'Выйти';

  @override
  String get userDataRefreshed => 'Данные пользователя обновлены';

  @override
  String get editProfile => 'Редактировать Профиль';

  @override
  String get settings => 'Настройки';

  @override
  String get other => 'Прочее';

  @override
  String get deleteGym => 'Удалить Зал';

  @override
  String deleteGymConfirmation(String name) {
    return 'Удалить \"$name\"?';
  }

  @override
  String get cancel => 'Отмена';

  @override
  String get delete => 'Удалить';

  @override
  String get logoutConfirmation => 'Выйти?';

  @override
  String get deleteAccount => 'Удалить Аккаунт';

  @override
  String get deleteAccountConfirmation => 'Удалить аккаунт? Это необратимо.';

  @override
  String get accountDeletedSuccessfully => 'Аккаунт успешно удалён';

  @override
  String get failedToDeleteAccount => 'Не удалось удалить аккаунт';

  @override
  String get failedToLoadGyms => 'Не удалось загрузить залы';

  @override
  String get gymAddedSuccessfully => 'Зал успешно добавлен';

  @override
  String get failedToAddGym => 'Не удалось добавить зал';

  @override
  String get gymUpdatedSuccessfully => 'Зал успешно обновлён';

  @override
  String get failedToUpdateGym => 'Не удалось обновить зал';

  @override
  String get gymDeletedSuccessfully => 'Зал успешно удалён';

  @override
  String get failedToDeleteGym => 'Не удалось удалить зал';

  @override
  String get birthdate => 'Дата рождения';

  @override
  String get gender => 'Пол';

  @override
  String get language => 'Язык';

  @override
  String get height => 'Рост';

  @override
  String get weight => 'Вес';

  @override
  String get heightUnit => 'см';

  @override
  String get weightUnit => 'кг';

  @override
  String heightWithUnit(double value) {
    return '$value см';
  }

  @override
  String weightWithUnit(double value) {
    return '$value кг';
  }

  @override
  String get goals => 'Цели';

  @override
  String get injuries => 'Травмы';

  @override
  String get limitations => 'Ограничения';

  @override
  String get conditions => 'Состояния';

  @override
  String get favorites => 'Избранное';

  @override
  String get personalDetails => 'Личные данные';

  @override
  String get healthAndGoals => 'Здоровье и цели';

  @override
  String get exercises => 'Упражнения';

  @override
  String get equipment => 'Оборудование';

  @override
  String startedDate(String date) {
    return 'Начало: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Год: $year';
  }

  @override
  String get myGyms => 'Залы';

  @override
  String get addGym => 'Добавить Зал';

  @override
  String get noGymsAddedYet => 'Залы ещё не добавлены';

  @override
  String get addYourFirstGym => 'Добавьте Свой Первый Зал';

  @override
  String get removeDefault => 'Убрать по Умолчанию';

  @override
  String get setAsDefault => 'Установить по Умолчанию';

  @override
  String get edit => 'Редактировать';

  @override
  String get quickActions => 'Быстрые Действия';

  @override
  String get dangerZone => 'Опасная Зона';

  @override
  String get completeYourProfile => 'Заполните Свой Профиль';

  @override
  String get updateYourProfileInfo => 'Обновите свой профиль ниже.';

  @override
  String get pleaseCompleteProfile => 'Заполните профиль. * = обязательно.';

  @override
  String get firstName => 'Имя';

  @override
  String get lastName => 'Фамилия';

  @override
  String get birthDate => 'Дата Рождения';

  @override
  String get male => 'Мужской';

  @override
  String get female => 'Женский';

  @override
  String get selectLanguage => 'Выберите язык';

  @override
  String get heightCm => 'Рост (см)';

  @override
  String get weightKg => 'Вес (кг)';

  @override
  String get required => 'Обязательно';

  @override
  String get invalid => 'Недействительно';

  @override
  String get pleaseSelectBirthDate => 'Пожалуйста, выберите дату рождения';

  @override
  String get pleaseAddAtLeastOneGoal =>
      'Пожалуйста, добавьте хотя бы одну цель';

  @override
  String get pleaseSelectLanguage => 'Пожалуйста, выберите язык';

  @override
  String get addAGoal => 'Добавить цель';

  @override
  String get injuryDescription => 'Описание травмы';

  @override
  String get year => 'Год';

  @override
  String get addALimitation => 'Добавить ограничение';

  @override
  String get addACondition => 'Добавить состояние';

  @override
  String get favoriteExercisesHint => 'напр. приседания, подтягивания, бег';

  @override
  String get favoriteEquipmentHint => 'напр. гантели, штанга, гиря';

  @override
  String get saveChanges => 'Сохранить Изменения';

  @override
  String get saveProfile => 'Сохранить Профиль';

  @override
  String get optionalLeaveEmpty => '(Необязательно)';

  @override
  String get optionalExercisesPrefer => '(Необязательно)';

  @override
  String get optionalEquipmentPrefer => '(Необязательно)';

  @override
  String get optionalWorkoutTypesPrefer => '(Необязательно)';

  @override
  String get favoriteExercises => 'Любимые Упражнения';

  @override
  String get favoriteEquipment => 'Любимое Оборудование';

  @override
  String get favoriteWorkoutTypes => 'Предпочитаемые Типы Тренировок';

  @override
  String get workoutTypeStrength => 'Сила';

  @override
  String get workoutTypeStrengthDescription =>
      'Развивайте максимальную силу с тяжёлыми весами и полным отдыхом';

  @override
  String get workoutTypeSupersets => 'Суперсеты';

  @override
  String get workoutTypeSupersetsDescription =>
      'Чередуйте противоположные мышцы для эффективной тренировки';

  @override
  String get workoutTypeCircuit => 'Круговая';

  @override
  String get workoutTypeCircuitDescription =>
      'Переходите между станциями с минимальным отдыхом для кондиционирования';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Каждую минуту: выполните повторения и отдыхайте до следующей минуты';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'Как можно больше раундов за отведённое время';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Чередуйте высокоинтенсивные интервалы с коротким восстановлением';

  @override
  String get workoutTypeForTime => 'На время';

  @override
  String get workoutTypeForTimeDescription =>
      'Завершите тренировку как можно быстрее';

  @override
  String get workoutTypeEndurance => 'Выносливость';

  @override
  String get workoutTypeEnduranceDescription =>
      'Продолжительная нагрузка умеренной интенсивности для аэробной способности';

  @override
  String get workoutTypeMobility => 'Мобильность';

  @override
  String get workoutTypeMobilityDescription =>
      'Улучшите диапазон движений и здоровье суставов';

  @override
  String get methodologyOptional => 'Методология (необязательно)';

  @override
  String get trainingTypeOptional => 'Тип тренировки (необязательно)';

  @override
  String get trainingTypeAuto => 'Авто';

  @override
  String get trainingTypeFreeWeights => 'Свободные веса';

  @override
  String get trainingTypeMachinesCables => 'Тренажёры и тросы';

  @override
  String get trainingTypeBodyweight => 'Собственный вес';

  @override
  String get trainingTypeBands => 'Эспандеры';

  @override
  String get trainingTypeSpecial => 'Другое / Специальное';

  @override
  String get methodologyAuto => 'Авто';

  @override
  String get goalsOptional => 'Цели (необязательно)';

  @override
  String get musclesOptional => 'Мышцы (необязательно)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Дополнительно';

  @override
  String get failedToUpdateProfile => 'Не удалось обновить профиль';

  @override
  String get activity => 'Активность';

  @override
  String get noTrainingsYet => 'Тренировок пока нет';

  @override
  String get generateFirstTraining => 'Создайте первую тренировку из Главной';

  @override
  String get noTrainingAvailable => 'Нет тренировок. Создайте.';

  @override
  String get availableTrainings => 'Доступные тренировки';

  @override
  String get pastTrainings => 'Прошлые тренировки';

  @override
  String get stale => 'Устарело';

  @override
  String get today => 'Сегодня';

  @override
  String get yesterday => 'Вчера';

  @override
  String daysAgo(int count) {
    return '$countд назад';
  }

  @override
  String get available => 'Доступно';

  @override
  String get completed => 'Завершено';

  @override
  String get completedSingular => 'Завершено';

  @override
  String get noPastTrainings => 'Пока нет завершённых тренировок';

  @override
  String get copied => 'Скопировано';

  @override
  String durationMin(int minutes) {
    return '$minutes мин';
  }

  @override
  String durationHr(int hours) {
    return '$hours ч';
  }

  @override
  String durationHrMin(int hours, int minutes) {
    return '$hours ч $minutes мин';
  }

  @override
  String get failedToLoadTrainings => 'Не удалось загрузить тренировки';

  @override
  String get startTraining => 'Начать Тренировку';

  @override
  String get cloneTraining => 'Клонировать Тренировку';

  @override
  String get addPartner => 'Добавить Партнёра';

  @override
  String get shareWithUser => 'Поделиться с Пользователем';

  @override
  String get deleteTraining => 'Удалить Тренировку';

  @override
  String get leaveTraining => 'Покинуть Тренировку';

  @override
  String get reportIssue => 'Сообщить о проблеме';

  @override
  String deleteTrainingConfirmation(String name) {
    return 'Удалить \"$name\"? Это необратимо.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return 'Покинуть \"$name\"? Вы больше не увидите её.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return 'Добавить $userName как партнёра к \"$trainingName\"?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return 'Клонировать \"$name\" в ваши тренировки?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return 'Поделиться \"$trainingName\" с $userName?';
  }

  @override
  String get trainingDeletedSuccessfully => 'Тренировка успешно удалена';

  @override
  String get failedToDeleteTraining => 'Не удалось удалить тренировку';

  @override
  String get leftTrainingSuccessfully => 'Тренировка успешно покинута';

  @override
  String get partnerAddedSuccessfully => 'Партнёр успешно добавлен';

  @override
  String get failedToAddPartner => 'Не удалось добавить партнёра';

  @override
  String get trainingSharedSuccessfully => 'Тренировка успешно отправлена';

  @override
  String get failedToShareTraining => 'Не удалось поделиться тренировкой';

  @override
  String get trainingCloned => 'Тренировка клонирована';

  @override
  String get failedToCloneTraining => 'Не удалось клонировать тренировку';

  @override
  String get trainingMarkedAsComplete => 'Тренировка завершена';

  @override
  String get failedToCompleteTraining => 'Не удалось завершить тренировку';

  @override
  String get feedback => 'Отзыв';

  @override
  String get feedbackUpdated => 'Отзыв обновлён';

  @override
  String get failedToUpdateFeedback => 'Не удалось обновить отзыв';

  @override
  String get reportSubmitted => 'Отчёт отправлен';

  @override
  String get failedToSubmitReport => 'Не удалось отправить отчёт';

  @override
  String get shuffleExercise => 'Сменить упражнение';

  @override
  String get exerciseShuffled => 'Упражнение изменено';

  @override
  String get failedToShuffleExercise => 'Не удалось сменить упражнение';

  @override
  String get strategy => 'Стратегия';

  @override
  String get typeSelection => 'Выбор Типа';

  @override
  String get progression => 'Прогрессия';

  @override
  String get constraints => 'Ограничения';

  @override
  String get researchApplied => 'Применённые Исследования';

  @override
  String get targetMuscles => 'Целевые Мышцы';

  @override
  String get naming => 'Наименование';

  @override
  String get trainingRoutines => 'Тренировка';

  @override
  String get noEquipment => 'Без оборудования';

  @override
  String blockNumber(int number) {
    return 'Блок $number';
  }

  @override
  String repeatsCount(int count) {
    return '${count}x';
  }

  @override
  String durationSeconds(int seconds) {
    return '$secondsс';
  }

  @override
  String restSeconds(int seconds) {
    return '$secondsс отдых';
  }

  @override
  String repsCount(int count) {
    return '$count повторений';
  }

  @override
  String weightKgValue(double value) {
    return '$value кг';
  }

  @override
  String get markAsComplete => 'Отметить как Завершённое';

  @override
  String get updateFeedback => 'Обновить Отзыв';

  @override
  String get references => 'Ссылки';

  @override
  String get literature => 'Литература';

  @override
  String get request => 'Request';

  @override
  String get describeIssue => 'Опишите проблему...';

  @override
  String get submit => 'Отправить';

  @override
  String get close => 'Закрыть';

  @override
  String get add => 'Добавить';

  @override
  String get update => 'Обновить';

  @override
  String get clone => 'Клонировать';

  @override
  String get copySummary => 'Копировать сводку';

  @override
  String get summaryCopied => 'Сводка скопирована в буфер обмена';

  @override
  String get routineWarmup => 'Разминка';

  @override
  String get routineWork => 'Работа';

  @override
  String get routineCooldown => 'Заминка';

  @override
  String get share => 'Поделиться';

  @override
  String get leave => 'Покинуть';

  @override
  String get tapToStart => 'Нажмите, чтобы начать';

  @override
  String get tapWhenDone => 'Нажмите, когда закончите';

  @override
  String get trainingCompleted => 'Тренировка Завершена!';

  @override
  String greatJobCompleting(String name) {
    return 'Отличная работа с $name';
  }

  @override
  String get done => 'Готово';

  @override
  String get complete => 'Завершить';

  @override
  String routineCounter(int current, int total) {
    return 'Программа $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Блок $current/$total';
  }

  @override
  String get exitTraining => 'Выйти из Тренировки?';

  @override
  String get whatWouldYouLikeToDo => 'Что делать?';

  @override
  String get exit => 'Выйти';

  @override
  String get continueTraining => 'Продолжить';

  @override
  String get stop => 'Стоп';

  @override
  String get stopTraining => 'Остановить Тренировку?';

  @override
  String get stopTrainingConfirm => 'Прогресс таймера будет потерян.';

  @override
  String get failedToMarkComplete => 'Не удалось завершить тренировку';

  @override
  String get durationMinutes => 'Продолжительность (минуты)';

  @override
  String get bodyweight => 'С собственным весом';

  @override
  String get gym => 'Зал';

  @override
  String get custom => 'Другое';

  @override
  String get noEquipmentBodyweightOnly => 'Только с собственным весом';

  @override
  String get noGymsDefinedCreateOne => 'Нет залов. Создайте в профиле.';

  @override
  String get selectAGym => 'Выбрать зал';

  @override
  String get addEquipment => 'Добавить Оборудование';

  @override
  String get addEquipmentAvailable => 'Добавьте доступное оборудование';

  @override
  String get includeWarmupCooldown => 'Включить разминку и заминку';

  @override
  String get equipmentPlaceholder => 'напр. Штанга, Гантели';

  @override
  String get customPromptOptional => 'Пользовательский Запрос (необязательно)';

  @override
  String get defaultPrompt => 'Промпт по умолчанию';

  @override
  String get defaultPromptHint =>
      'Постоянные указания для каждой сгенерированной тренировки, напр. избегать ударных прыжков';

  @override
  String get useDefaultPrompt => 'Использовать промпт профиля';

  @override
  String get noProfilePromptSet =>
      'Промпт профиля не задан. Добавьте его в профиле, чтобы включить.';

  @override
  String get focusOnUpperBody => 'напр. Сосредоточиться на верхней части тела';

  @override
  String get trainingPartnersOptional => 'Партнёр';

  @override
  String get generatingTraining => 'Создаём вашу тренировку...';

  @override
  String get thisMayTakeAMoment => 'Это может занять некоторое время';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Генерация не удалась, попытка #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully => 'Тренировка успешно создана!';

  @override
  String get failedToGenerateTraining => 'Не удалось создать тренировку';

  @override
  String get generationAlreadyInProgress =>
      'Тренировка уже создаётся. Дождитесь её завершения.';

  @override
  String get stillGenerating => 'Тренировка всё ещё создаётся...';

  @override
  String get generate => 'Создать';

  @override
  String get generationStepAnalyzeRecovery => 'Анализ данных восстановления...';

  @override
  String get generationStepReviewHistory => 'Обзор истории тренировок...';

  @override
  String get generationStepCheckConstraints => 'Проверка ограничений...';

  @override
  String get generationStepPickType => 'Выбор типа тренировки...';

  @override
  String get generationStepPickStrategy => 'Выбор стратегии...';

  @override
  String get generationStepSelectExercises => 'Подбор упражнений...';

  @override
  String get generationStepProgramLoad =>
      'Программирование подходов и повторений...';

  @override
  String get generationStepWriteCopy => 'Создание описания тренировки...';

  @override
  String get generationStepStructure => 'Завершение...';

  @override
  String get generationStepDeriveParams => 'Планирование тренировки...';

  @override
  String get generationStepTargetMuscles => 'Определение целевых мышц...';

  @override
  String get editGym => 'Редактировать Зал';

  @override
  String get gymName => 'Название Зала';

  @override
  String get gymNamePlaceholder => 'напр. Домашний Зал, World Class';

  @override
  String get availableWeights => 'Доступные Веса';

  @override
  String get availableWeightsHint =>
      'Настройте варианты веса для модификаторов с отягощением в этом зале.';

  @override
  String get noEquipmentAddedYet => 'Оборудование ещё не добавлено';

  @override
  String get pleaseEnterGymName => 'Пожалуйста, введите название зала';

  @override
  String get addAllEquipment => 'Добавить Все';

  @override
  String get failedToLoadEquipment => 'Не удалось загрузить оборудование';

  @override
  String get selectUser => 'Выбрать Пользователя';

  @override
  String get searchByName => 'Поиск по имени';

  @override
  String get noUsersAvailable => 'Пользователи недоступны';

  @override
  String get noMatchingUsers => 'Подходящих пользователей нет';

  @override
  String get noMatchingEquipment => 'Подходящего оборудования нет';

  @override
  String get instructions => 'Инструкции';

  @override
  String get howWasYourTraining => 'Как прошла тренировка?';

  @override
  String get anyAdditionalComments => 'Дополнительные комментарии?';

  @override
  String get actualDuration => 'Фактическая длительность (мин)';

  @override
  String get performedValues => 'Фактические значения';

  @override
  String get notPerformed => 'Не выполнено';

  @override
  String get repsLabel => 'Повторения';

  @override
  String get durationSecondsLabel => 'Длительность (с)';

  @override
  String get impossible => 'Не могу';

  @override
  String get tooHard => 'Слишком сложно';

  @override
  String get ok => 'ОК';

  @override
  String get easy => 'Легко';

  @override
  String get tooEasy => 'Слишком легко';

  @override
  String get flag => 'Отметить';

  @override
  String get profile => 'Профиль';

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
    return 'Далее: $name';
  }

  @override
  String get rest => 'Отдых';

  @override
  String get upcoming => 'Предстоящие';

  @override
  String get yourProgress => 'Ваш прогресс';

  @override
  String trainingsCompleted(int count) {
    return '$count тренировок завершено';
  }

  @override
  String get completedTrainings => 'завершённых тренировок';

  @override
  String get partneredTrainings => 'совместных тренировок';

  @override
  String get muscleActivity => 'Мышечная активность';

  @override
  String get failedToLoadProgress => 'Не удалось загрузить прогресс';

  @override
  String get noProgressYet => 'Завершите тренировки, чтобы увидеть прогресс';

  @override
  String get calibration => 'Калибровка';

  @override
  String get calibrationAutoOnlyHint =>
      'Во время калибровки доступна только автоматическая генерация тренировок — вы по-прежнему можете добавить партнёра, изменить длительность или выбрать зал и оборудование';

  @override
  String get calibrationGlobal => 'Общий';

  @override
  String get calibrationNeeded =>
      'Завершите первую тренировку, чтобы Vigor откалибровал рекомендации под ваш уровень';

  @override
  String get calibrationDescription =>
      'Во время калибровки платформа собирает данные из ваших отзывов, чтобы сделать первоначальную оценку вашего физического состояния и уровня';

  @override
  String get calibrationInProgress =>
      'Ваши тренировки становятся умнее с каждым занятием';

  @override
  String get calibrationTrainingNote =>
      'Эта тренировка может не полностью соответствовать вашим целям — система ещё изучает ваш уровень и отдаёт приоритет разнообразию движений для построения полного профиля';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total групп мышц откалибровано';
  }

  @override
  String get capabilities => 'Возможности';

  @override
  String get muscleHeatMap => 'Тепловая карта мышц';

  @override
  String get heatResting => 'В покое';

  @override
  String get heatRecovered => 'Восстановлен';

  @override
  String get heatActive => 'Активен';

  @override
  String get heatWarm => 'Тёплый';

  @override
  String get heatHot => 'Горячий';

  @override
  String get noTrainingsCompletedYet =>
      'Начни тренироваться, чтобы увидеть что-то здесь';

  @override
  String get theme => 'Тема';

  @override
  String get themeAuto => 'Авто';

  @override
  String get themeLight => 'Светлая';

  @override
  String get themeDark => 'Тёмная';

  @override
  String get themeAutoDescription => 'Следовать настройкам системы';

  @override
  String get appearance => 'Внешний вид';

  @override
  String get trainingDefaults => 'По умолчанию';

  @override
  String get defaultDuration => 'Длительность тренировки';

  @override
  String get warmupCooldown => 'Разминка и заминка';

  @override
  String get timer => 'Таймер';

  @override
  String get intervalJingle => 'Свисток при смене интервала';

  @override
  String get duckOtherAudio => 'Приглушить другое аудио';

  @override
  String get duckOtherAudioDescription =>
      'Уменьшает громкость музыки и других приложений во время свистка';

  @override
  String get liveTimerNotification => 'Живое уведомление таймера';

  @override
  String get liveTimerNotificationDescription =>
      'Показывать прошедшее время и элементы управления в строке состояния во время тренировки';

  @override
  String get goalHypertrophy => 'Набор массы';

  @override
  String get goalHypertrophyDescription =>
      'Наращивайте мышечную массу с силовыми тренировками';

  @override
  String get goalFatLoss => 'Сжигание жира';

  @override
  String get goalFatLossDescription =>
      'Сжигайте калории и уменьшайте жир с интенсивными тренировками';

  @override
  String get goalToning => 'Рельеф';

  @override
  String get goalToningDescription =>
      'Развивайте рельефные мышцы и атлетичную фигуру';

  @override
  String get goalPosture => 'Осанка';

  @override
  String get goalPostureDescription => 'Укрепите спину и кор для лучшей осанки';

  @override
  String get goalRehabilitation => 'Реабилитация';

  @override
  String get goalRehabilitationDescription =>
      'Безопасные упражнения для восстановления после травм';

  @override
  String get goalWellness => 'Здоровье';

  @override
  String get goalWellnessDescription =>
      'Сбалансированные тренировки для здоровья и снятия стресса';

  @override
  String get goalFlexibility => 'Гибкость';

  @override
  String get goalFlexibilityDescription =>
      'Улучшите подвижность с растяжкой и мобильностью';

  @override
  String get goalSports => 'Спортивные результаты';

  @override
  String get goalSportsDescription =>
      'Улучшите атлетические способности с силой и ловкостью';

  @override
  String get lastSevenDays => 'Последние 7 дней';

  @override
  String get trainingPlan => 'План тренировок';

  @override
  String get sessionsPerWeek => 'Тренировок в неделю';

  @override
  String get sessionDuration => 'Длительность тренировки';

  @override
  String get preferredTime => 'Предпочтительное время';

  @override
  String get recommendedTime => 'Рекомендуемое время';

  @override
  String get methodologyMix => 'Микс методологий';

  @override
  String get pastWeeks => 'Прошлые недели';

  @override
  String get weeklyTarget => 'Цель на неделю';

  @override
  String daysLeft(int count) {
    return '$count дней осталось';
  }

  @override
  String get recommended => 'Рекомендуется';

  @override
  String get duration => 'Продолжительность';

  @override
  String get familyHorizontalPush => 'Жим';

  @override
  String get familyHorizontalPull => 'Тяга';

  @override
  String get familyVerticalPush => 'Жим вверх';

  @override
  String get familyVerticalPull => 'Подтягивание';

  @override
  String get familySquat => 'Присед';

  @override
  String get familyHinge => 'Наклон';

  @override
  String get familyCore => 'Кор';

  @override
  String get familyCarry => 'Перенос';

  @override
  String get familyCardio => 'Кардио';

  @override
  String get familyMobility => 'Мобильность';

  @override
  String get familyBalance => 'Баланс';

  @override
  String get trainingQuality => 'Как вам эта тренировка?';

  @override
  String get trainingQualityHint =>
      'Помогает нам оценить качество сгенерированной тренировки';

  @override
  String get qualityReasonHint => 'Что можно улучшить?';

  @override
  String get good => 'Хорошо';

  @override
  String get bad => 'Плохо';

  @override
  String get loadingMsg1 => 'Анализ вашего профиля...';

  @override
  String get loadingMsg2 => 'Подбор упражнений...';

  @override
  String get loadingMsg3 => 'Построение программы...';

  @override
  String get loadingMsg4 => 'Расчёт тренировочного объёма...';

  @override
  String get loadingMsg5 => 'Оптимизация интервалов отдыха...';

  @override
  String get loadingMsg6 => 'Сверка с научными данными...';

  @override
  String get loadingMsg7 => 'Балансировка мышечных групп...';

  @override
  String get loadingMsg8 => 'Составление плана прогрессии...';

  @override
  String get loadingMsg9 => 'Настройка интенсивности...';

  @override
  String get loadingMsg10 => 'Проверка двигательных паттернов...';

  @override
  String get loadingMsg11 => 'Оценка потребности в восстановлении...';

  @override
  String get loadingMsg12 => 'Выбор вариантов упражнений...';

  @override
  String get loadingMsg13 => 'Структурирование блоков...';

  @override
  String get loadingMsg14 => 'Определение рабочих интервалов...';

  @override
  String get loadingMsg15 => 'Применение спортивной науки...';

  @override
  String get loadingMsg16 => 'Планирование разминки...';

  @override
  String get loadingMsg18 => 'Оценка распределения нагрузки...';

  @override
  String get loadingMsg19 => 'Персонализация тренировки...';

  @override
  String get loadingMsg20 => 'Почти готово...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Оптимизация для $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Адаптация с учётом травм...';

  @override
  String get loadingMsgFavorites => 'Приоритет любимым упражнениям...';

  @override
  String get loadingMsgConditions => 'Адаптация к вашим условиям...';

  @override
  String loadingMsgMethodology(String methodology) {
    return 'Разработка сессии $methodology...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Тренировка: $type...';
  }

  @override
  String get loadingMsgPartners => 'Координация парной тренировки...';

  @override
  String loadingMsgGym(String gym) {
    return 'Загрузка оборудования $gym...';
  }

  @override
  String get loadingMsgHistory => 'Анализ последних тренировок...';

  @override
  String get loadingRetryMsg1 => 'хмм, не получилось — пробую снова';

  @override
  String get loadingRetryMsg2 => 'попробую ещё раз...';

  @override
  String get loadingRetryMsg3 => 'не совсем — ещё одна попытка';

  @override
  String get loadingRetryMsg4 => 'ещё одна попытка, подождите';

  @override
  String get loadingRetryMsg5 => 'ой, перекалибровка...';

  @override
  String get loadingRetryMsg6 => 'почти получилось — пробую снова';

  @override
  String nSelected(int count) {
    return '$count выбрано';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return 'Удалить $count тренировок?';
  }

  @override
  String get trainingsDeletedSuccessfully => 'Тренировки успешно удалены';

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
  String get pendingFeedbacks => 'Ожидающие отзывы';

  @override
  String get pendingFeedbacksDescription =>
      'Некоторые ваши тренировки отмечены как завершённые, но не имеют вашего отзыва. Отзывы помогают улучшить рекомендации для будущих тренировок.';

  @override
  String get equipmentPartner => 'Партнёр';

  @override
  String get equipmentBalanceBoard => 'Балансборд';

  @override
  String get equipmentBand => 'Резинка';

  @override
  String get equipmentBarbell => 'Штанга';

  @override
  String get equipmentBench => 'Скамья';

  @override
  String get equipmentBox => 'Тумба';

  @override
  String get equipmentBosuBall => 'Босу';

  @override
  String get equipmentCable => 'Блочный тренажёр';

  @override
  String get equipmentDipStation => 'Брусья';

  @override
  String get equipmentDumbbell => 'Гантель';

  @override
  String get equipmentEllipticalMachine => 'Эллиптический тренажёр';

  @override
  String get equipmentEzBarbell => 'EZ-гриф';

  @override
  String get equipmentHammer => 'Кувалда';

  @override
  String get equipmentKettlebell => 'Гиря';

  @override
  String get equipmentMedicineBall => 'Медицинский мяч';

  @override
  String get equipmentOlympicBarbell => 'Олимпийский гриф';

  @override
  String get equipmentPullUpBar => 'Турник';

  @override
  String get equipmentResistanceBand => 'Резинка для фитнеса';

  @override
  String get equipmentRings => 'Гимнастические кольца';

  @override
  String get equipmentRoller => 'Массажный ролик';

  @override
  String get equipmentRope => 'Скакалка';

  @override
  String get equipmentRowingMachine => 'Гребной тренажёр';

  @override
  String get equipmentSkiergMachine => 'Скиэрг';

  @override
  String get equipmentSmithMachine => 'Тренажёр Смита';

  @override
  String get equipmentStabilityBall => 'Фитбол';

  @override
  String get equipmentStationaryBike => 'Велотренажёр';

  @override
  String get equipmentStepmillMachine => 'Степпер';

  @override
  String get equipmentTire => 'Покрышка';

  @override
  String get equipmentTreadmill => 'Беговая дорожка';

  @override
  String get equipmentTrapBar => 'Трэп-гриф';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Ручной эргометр';

  @override
  String get equipmentWheelRoller => 'Ролик для пресса';

  @override
  String get muscleChest => 'Грудь';

  @override
  String get muscleBack => 'Спина';

  @override
  String get muscleShoulders => 'Плечи';

  @override
  String get muscleArms => 'Руки';

  @override
  String get muscleCore => 'Корпус';

  @override
  String get muscleGlutes => 'Ягодицы';

  @override
  String get muscleLegs => 'Ноги';

  @override
  String get modifierWeightedVest => 'Утяжелённый жилет';

  @override
  String get modifierParallettes => 'Паралетсы';

  @override
  String get modifierAnkleWeights => 'Утяжелители для ног';

  @override
  String get modifierDipBelt => 'Пояс для отягощений';

  @override
  String get modifierPushUpBars => 'Упоры для отжиманий';

  @override
  String get modifierResistanceBands => 'Резинки для фитнеса';

  @override
  String get modifierWeight => 'Вес';

  @override
  String get modifierWristWeights => 'Утяжелители на запястья';

  @override
  String get healthData => 'Данные о здоровье';

  @override
  String get healthConnected => 'Подключено';

  @override
  String get healthSynchronizing => 'Синхронизация...';

  @override
  String get healthSynchronized => 'Синхронизировано';

  @override
  String get healthSynchronize => 'Синхронизировать сейчас';

  @override
  String get healthNotConnected => 'Не подключено';

  @override
  String get healthNativeOnly => 'Доступно на iOS и Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Создание ваших личных показателей ($days/14 дней)';
  }

  @override
  String get healthSyncNoData => 'На устройстве не найдены данные о здоровье';

  @override
  String get healthSyncFailed => 'Sync failed';

  @override
  String healthSyncFailedDetail(String error) {
    return 'Data read from device but upload failed: $error';
  }

  @override
  String get healthSyncTypeFull => 'Полная';

  @override
  String get healthSyncTypeIncremental => 'Инкрементальная';

  @override
  String healthSourceData(int metrics, int sessions) {
    return '$metrics метр. · $sessions сеансов';
  }

  @override
  String get healthBackend => 'Сервер';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days дн. · $sessions сеансов';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Отключить и удалить данные';

  @override
  String get healthDisconnectConfirmation =>
      'Отключить данные о здоровье? Все синхронизированные данные будут удалены. Это действие необратимо.';

  @override
  String get healthDisconnectedSuccessfully => 'Данные о здоровье отключены';

  @override
  String get failedToDisconnectHealth =>
      'Не удалось отключить данные о здоровье';

  @override
  String get healthConnect => 'Подключить';

  @override
  String get healthMetrics => 'Данные здоровья';

  @override
  String get healthAdjustment => 'Корректировка по здоровью';

  @override
  String get healthPermissionsTitle => 'Подключите носимое устройство';

  @override
  String get healthPermissionsDescription =>
      'Vigor читает ваши данные о здоровье для персонализации тренировок. Лучшие данные о сне, восстановлении и активности — более умные рекомендации.';

  @override
  String get healthPermissionsReadOnly =>
      'Рост и вес синхронизируются с Здоровьем';

  @override
  String get healthPermissionsSleep => 'Продолжительность и фазы сна';

  @override
  String get healthPermissionsHrv => 'Вариабельность сердечного ритма (ВСР)';

  @override
  String get healthPermissionsRhr => 'Пульс в покое';

  @override
  String get healthPermissionsSteps => 'Ежедневные шаги';

  @override
  String get healthPermissionsWorkouts => 'Тренировки и пульс';

  @override
  String get healthPermissionsGrant => 'Подключить данные о здоровье';

  @override
  String get healthPermissionsSkip => 'Не сейчас';

  @override
  String get healthPermissionsGranted => 'Данные о здоровье подключены';

  @override
  String get healthPermissionsDenied => 'Разрешения не были предоставлены';

  @override
  String get healthOnboardingTitle => 'Подключите устройство';

  @override
  String get healthOnboardingDescription =>
      'Подключите данные о здоровье, и Vigor адаптирует тренировки к вашему сну, восстановлению и активности.';

  @override
  String get healthOnboardingConnect => 'Подключить';

  @override
  String get healthOnboardingDismiss => 'Может быть позже';

  @override
  String get readinessTitle => 'Готовность на сегодня';

  @override
  String get readinessGreen => 'Тренируйся сегодня!';

  @override
  String get readinessYellow => 'Сегодня полегче';

  @override
  String get readinessRed => 'Отдохни — ты вымотан';

  @override
  String get readinessWellDone => 'Отличная работа сегодня!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Отличная работа: тренировка на сегодня уже сделана, восстановление хорошее.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Отличная работа: тренировка на сегодня уже сделана. Восстановление ещё неполное.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Отличная работа: тренировка на сегодня уже сделана. Восстановление низкое, теперь отдохните.';

  @override
  String get readinessMetricSleep => 'Сон';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'ЧСС в покое';

  @override
  String get readinessMetricBaseline => 'Базовый уровень';

  @override
  String get readinessMetricAvg7Days => 'Среднее за 7 дней';

  @override
  String get readinessMetricLoad => 'Недавняя нагрузка';

  @override
  String get readinessLoadVigor => 'Тренировки Vigor';

  @override
  String get readinessLoadExternal => 'Внешняя активность';

  @override
  String get readinessLast3Days => 'Последние 3 дня';

  @override
  String get readinessLast7Days => 'Последние 7 дней';

  @override
  String get readinessSummaryGreen =>
      'Вы готовы тренироваться сегодня — восстановление хорошее.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'Вы готовы тренироваться сегодня, хотя $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Сегодня занимайтесь спокойно: восстановление неполное.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Сегодня занимайтесь спокойно: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Сегодня лучше отдохнуть: восстановления недостаточно.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Сегодня лучше отдохнуть: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'сон был немного коротким';

  @override
  String get readinessDriverSleepStrong => 'вы плохо спали';

  @override
  String get readinessDriverHrvMild =>
      'вариабельность сердечного ритма немного низкая';

  @override
  String get readinessDriverHrvStrong =>
      'вариабельность сердечного ритма низкая';

  @override
  String get readinessDriverRhrMild => 'пульс в покое немного высокий';

  @override
  String get readinessDriverRhrStrong => 'пульс в покое высокий';

  @override
  String get readinessDriverLoad => 'нагрузка последних дней была высокой';

  @override
  String get healthInstallHcTitle => 'Требуется Health Connect';

  @override
  String get healthInstallHcDescription =>
      'Health Connect необходим для синхронизации данных с носимого устройства. Установите его из Play Store.';

  @override
  String get healthInstallHc => 'Установить Health Connect';

  @override
  String get heartRate => 'Пульс';

  @override
  String get avgHr => 'Ср. пульс';

  @override
  String get maxHr => 'Макс. пульс';

  @override
  String get bpm => 'уд/мин';

  @override
  String get hrZones => 'Пульсовые зоны';

  @override
  String get hrZone1 => 'Зона 1';

  @override
  String get hrZone2 => 'Зона 2';

  @override
  String get hrZone3 => 'Зона 3';

  @override
  String get hrZone4 => 'Зона 4';

  @override
  String get hrZone5 => 'Зона 5';

  @override
  String get healthDailySleep => 'Сон';

  @override
  String get healthDailyRestingHr => 'Пульс покоя';

  @override
  String get healthDailyHrv => 'ВСР';

  @override
  String get healthDailySteps => 'Шаги';

  @override
  String get healthDailyCalories => 'Калории';

  @override
  String get healthDailyNoData => 'Нет данных о здоровье';

  @override
  String get externalWorkout => 'Внешняя тренировка';

  @override
  String get exerciseTypeRunning => 'Бег';

  @override
  String get exerciseTypeWalking => 'Ходьба';

  @override
  String get exerciseTypeBiking => 'Велосипед';

  @override
  String get exerciseTypeYoga => 'Йога';

  @override
  String get exerciseTypeSwimming => 'Плавание';

  @override
  String get exerciseTypeHiking => 'Пеший поход';

  @override
  String get exerciseTypeStrengthTraining => 'Силовая тренировка';

  @override
  String get exerciseTypeFunctionalStrengthTraining =>
      'Функциональная тренировка';

  @override
  String get exerciseTypeTraditionalStrengthTraining => 'Силовая тренировка';

  @override
  String get exerciseTypeRunningTreadmill => 'Беговая дорожка';

  @override
  String get exerciseTypeBikingStationary => 'Велотренажёр';

  @override
  String get exerciseTypeWalkingTreadmill => 'Ходьба на дорожке';

  @override
  String get exerciseTypeRowing => 'Гребля';

  @override
  String get exerciseTypePilates => 'Пилатес';

  @override
  String get exerciseTypeDancing => 'Танцы';

  @override
  String get exerciseTypeElliptical => 'Эллиптический';

  @override
  String get exerciseTypeStairClimbing => 'Подъём по лестнице';

  @override
  String get exerciseTypeOther => 'Тренировка';

  @override
  String get appLogs => 'Журналы приложения';

  @override
  String get viewLogs => 'Просмотр журналов';

  @override
  String get exportLogs => 'Экспорт журналов';

  @override
  String get clearLogs => 'Очистить журналы';

  @override
  String get noLogsYet => 'Журналы пока пусты';

  @override
  String get logsCleared => 'Журналы очищены';

  @override
  String logEntries(int count) {
    return '$count записей';
  }

  @override
  String get generateSession => 'Создать Сеанс';

  @override
  String get flowSession => 'Flow-сеанс';

  @override
  String get flowSessionDescription =>
      'Йога, растяжка и мобильность для восстановления и самочувствия';

  @override
  String get loadingMsgFlow1 => 'Определение недавно тренированных мышц...';

  @override
  String get loadingMsgFlow2 =>
      'Разработка вашего восстановительного потока...';

  @override
  String get loadingMsgFlow3 => 'Подбор поз для вашей мобильности...';

  @override
  String get loadingMsgFlow4 => 'Проверка безопасных движений при травмах...';

  @override
  String get loadingMsgFlow5 =>
      'Составление вашей осознанной последовательности движений...';

  @override
  String get noFlowSessionsYet => 'Пока нет flow-сеансов';

  @override
  String get generateFirstFlow =>
      'Создайте первый flow-сеанс, чтобы начать восстановление и растяжку.';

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
  String get trajectory => 'Траектория';

  @override
  String get refine => 'Доработать';

  @override
  String get refineDescription =>
      'Опишите, что изменить. Всё остальное останется как есть.';

  @override
  String get refinePromptHint =>
      'например, Замени приседания подтягиваниями, сделай короче';

  @override
  String get aiUnavailableDuringCalibration =>
      'Пока недоступно — функции ИИ разблокируются после завершения калибровки';

  @override
  String get failedToRefineTraining => 'Не удалось доработать тренировку';

  @override
  String get stack => 'Стек';

  @override
  String get parentTraining => 'Родительская тренировка';

  @override
  String get childTraining => 'Дочерняя тренировка';

  @override
  String get gymPrompt => 'Промпт зала';

  @override
  String get gymPromptHint =>
      'Постоянные указания для этого зала, напр. начинать с 5 минут на дорожке';

  @override
  String get useGymPrompt => 'Использовать промпт зала';

  @override
  String get muscleChallengeTitle => 'Насколько нагрузилась каждая мышца?';

  @override
  String get muscleChallengeBarely => 'Слабо';

  @override
  String get muscleChallengeRight => 'В самый раз';

  @override
  String get muscleChallengeLimit => 'На пределе';

  @override
  String get jointPainTitle => 'Что-нибудь болело?';

  @override
  String get stillSoreTitle => 'Ещё болит после прошлой тренировки?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Финальная проверка не пройдена: $reason. Перезапуск с этапа «$node» (попытка $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'указанный риск не смягчён в программе';

  @override
  String get finalizationReasonAdherence =>
      'явный элемент запроса отсутствует или противоречит программе';

  @override
  String get finalizationReasonCopyTruth =>
      'описание утверждает то, чего нет в программе';

  @override
  String get finalizationReasonCoherence =>
      'структура тренировки несогласована';

  @override
  String get finalizationReasonGate =>
      'программа нарушает жёсткое ограничение (оборудование, исключение или противопоказание)';

  @override
  String get generationNodeDeriveParams => 'планирование запроса';

  @override
  String get generationNodeAnalyzeRecovery => 'анализ восстановления';

  @override
  String get generationNodeReviewHistory => 'обзор истории';

  @override
  String get generationNodeCheckConstraints => 'проверка ограничений';

  @override
  String get generationNodePickType => 'выбор типа';

  @override
  String get generationNodePickStrategy => 'выбор стратегии';

  @override
  String get generationNodeTargetMuscles => 'определение мышц';

  @override
  String get generationNodeSelectExercises => 'подбор упражнений';

  @override
  String get generationNodeProgramLoad => 'программирование нагрузки';

  @override
  String get generationNodeWriteCopy => 'описание тренировки';

  @override
  String get sessionModeMobility => 'Мобильность';

  @override
  String get signInWithEmail => 'Войти по электронной почте';

  @override
  String get createAccount => 'Создать аккаунт';

  @override
  String get haveAuthLink => 'У меня есть ссылка из письма';

  @override
  String get emailLabel => 'Электронная почта';

  @override
  String get passwordLabel => 'Пароль';

  @override
  String get confirmPasswordLabel => 'Подтвердите пароль';

  @override
  String get currentPasswordLabel => 'Текущий пароль';

  @override
  String get newPasswordLabel => 'Новый пароль';

  @override
  String get signInAction => 'Войти';

  @override
  String get forgotPassword => 'Забыли пароль?';

  @override
  String get invalidCredentials =>
      'Электронная почта или пароль не распознаны.';

  @override
  String get passwordLengthRule => 'Используйте от 12 до 128 символов.';

  @override
  String get passwordMismatch => 'Пароли не совпадают.';

  @override
  String get passwordEqualsEmail =>
      'Пароль должен отличаться от имени в адресе почты.';

  @override
  String get invalidEmail => 'Введите действительный адрес почты.';

  @override
  String get checkMailTitle => 'Проверьте почту';

  @override
  String get checkMailBody =>
      'Если адрес может получать почту, письмо уже в пути. Откройте ссылку в нём, чтобы продолжить.';

  @override
  String get resendEmail => 'Отправить снова';

  @override
  String get resendSent => 'Запрос отправлен. Подождите несколько минут.';

  @override
  String get resetPasswordTitle => 'Сброс пароля';

  @override
  String get sendResetLink => 'Отправить ссылку для сброса';

  @override
  String get backToSignIn => 'Назад ко входу';

  @override
  String get verifyEmailTitle => 'Подтвердите адрес почты';

  @override
  String get verifyEmailBody =>
      'Нажмите кнопку, чтобы подтвердить адрес и завершить создание аккаунта.';

  @override
  String get verifyEmailAction => 'Подтвердить почту';

  @override
  String get verifyEmailDone => 'Адрес подтверждён. Войдите, чтобы продолжить.';

  @override
  String get alreadyRegisteredNotice =>
      'У этого адреса уже есть аккаунт. Войдите.';

  @override
  String get resetLinkBody =>
      'Выберите новый пароль. Все активные сессии будут завершены.';

  @override
  String get resetPasswordAction => 'Установить новый пароль';

  @override
  String get resetPasswordDone => 'Пароль обновлён. Войдите с новым паролем.';

  @override
  String get authLinkInvalid =>
      'Эта ссылка недействительна или истекла. Запросите новую.';

  @override
  String get pasteLinkTitle => 'Вставьте ссылку';

  @override
  String get pasteLinkHint => 'Ссылка из письма';

  @override
  String get pasteLinkAction => 'Открыть ссылку';

  @override
  String get pasteLinkInvalid => 'Это не похоже на ссылку из письма Vigor.';

  @override
  String get showPassword => 'Показать пароль';

  @override
  String get hidePassword => 'Скрыть пароль';

  @override
  String get accountSection => 'Аккаунт';

  @override
  String get signInMethods => 'Способы входа';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'Почта и пароль';

  @override
  String get verifiedLabel => 'Подтверждено';

  @override
  String get noPasswordSet => 'Пароль не задан';

  @override
  String get passwordSet => 'Пароль задан';

  @override
  String get setPasswordAction => 'Задать пароль';

  @override
  String get changePasswordAction => 'Изменить пароль';

  @override
  String get linkGoogleAction => 'Связать Google';

  @override
  String get googleLinked => 'Google связан.';

  @override
  String get linkDifferentEmailTitle => 'Другой адрес почты';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'Аккаунт Google использует $googleEmail, а этот аккаунт — $accountEmail. Связать всё равно?';
  }

  @override
  String get linkGoogleConflict =>
      'Этот аккаунт Google связан с другим аккаунтом.';

  @override
  String get freshSignInRequired => 'Войдите снова и сразу задайте пароль.';

  @override
  String get passwordUpdated => 'Пароль обновлён.';

  @override
  String get genericAuthError => 'Что-то пошло не так. Попробуйте снова.';

  @override
  String get registrationsDisabled =>
      'Регистрация закрыта. Войдите с существующим аккаунтом.';

  @override
  String get identitiesLoadError => 'Не удалось загрузить способы входа.';

  @override
  String get retryAction => 'Повторить';

  @override
  String get linkGoogleConfirmAction => 'Связать всё равно';

  @override
  String get overrideValues => 'Изменить фактические значения';

  @override
  String get revertOverride => 'Сбросить';

  @override
  String get revertAllOverrides => 'Сбросить всё';

  @override
  String get ratingRefersToProposed =>
      'Оценивайте изначально предложенную дозу, а не выполненную.';

  @override
  String proposedDose(String dose) {
    return 'Предложено: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Выполнено: $dose';
  }

  @override
  String get plansTitle => 'Планы тренера';

  @override
  String get addPlan => 'Добавить план';

  @override
  String get noPlansYet => 'Планов пока нет';

  @override
  String get planArchived => 'В архиве';

  @override
  String get planArchive => 'В архив';

  @override
  String get planUnarchive => 'Восстановить';

  @override
  String planNextDay(String label) {
    return 'Следующий: $label';
  }

  @override
  String planDaysCount(int count) {
    return 'Дней: $count';
  }

  @override
  String get planBuilderTitle => 'Новый план';

  @override
  String get planEditTitle => 'Изменить план';

  @override
  String get planName => 'Название плана';

  @override
  String get planNamePlaceholder => 'напр. Силовой блок A';

  @override
  String get planAddDay => 'Добавить день';

  @override
  String get planRemoveDay => 'Удалить день';

  @override
  String get planDayLabel => 'Название дня';

  @override
  String get planDayLabelPlaceholder => 'напр. Ноги';

  @override
  String get planWorkArea => 'Работа';

  @override
  String get planAddWorkSection => 'Добавить рабочий раздел';

  @override
  String get planWorkSectionLabel => 'Название раздела (необязательно)';

  @override
  String get planAddBlock => 'Добавить блок';

  @override
  String get planBlockRepeats => 'Повторы блока';

  @override
  String get planBlockRestSeconds => 'Отдых между повторами (с, необязательно)';

  @override
  String get planAddExercise => 'Добавить упражнение';

  @override
  String get planAddAlternative => 'Добавить альтернативу (ИЛИ)';

  @override
  String get planAlternativeOr => 'или';

  @override
  String get planRemove => 'Удалить';

  @override
  String get planWeightOptional => 'Предписанный вес (кг, необязательно)';

  @override
  String get planRestOptionalSeconds =>
      'Отдых после упражнения (с, необязательно)';

  @override
  String get planRecapTitle => 'Сводка плана';

  @override
  String get planRecapEdit => 'Вернуться к редактированию';

  @override
  String get planConfirmSave => 'Подтвердить и сохранить';

  @override
  String get planSaved => 'План сохранён';

  @override
  String get planSaveFailed => 'Не удалось сохранить план';

  @override
  String get planValidationName => 'Укажите название плана';

  @override
  String get planValidationDayEmpty => 'В каждом дне нужен хотя бы один блок';

  @override
  String get planValidationBlockEmpty =>
      'В каждом блоке нужно хотя бы одно упражнение';

  @override
  String get planValidationDose =>
      'Укажите повторы или длительность для каждого упражнения';

  @override
  String get planRestByVigor => 'Отдых задаёт Vigor';

  @override
  String get planMode => 'План';

  @override
  String get planSelectPlan => 'План тренера';

  @override
  String get planNoPlansAvailable =>
      'Нет активных планов. Создайте план в профиле.';

  @override
  String get planSelectDay => 'День';

  @override
  String planProposedDay(String label) {
    return 'Предложен: $label';
  }

  @override
  String get planPostponeTitle => 'Отложить этот день плана?';

  @override
  String planPostponeMessage(int score) {
    return 'Готовность низкая ($score). День плана остаётся в очереди: сегодня попробуйте индивидуальную тренировку или мобильность.';
  }

  @override
  String get planPostponeCustom => 'Индивидуальная тренировка';

  @override
  String get planPostponeMobility => 'Мобильность';

  @override
  String get planDeviationsTitle => 'Отклонения от плана';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise заменено на $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise пропущено';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise заменено на $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Оборудование недоступно';

  @override
  String get planDeviationReasonSafety => 'Безопасность';

  @override
  String get swapExercise => 'Заменить упражнение';

  @override
  String get revertSwap => 'Отменить замену';

  @override
  String proposedExercise(String exercise) {
    return 'Предложено: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Замена в отзыве';

  @override
  String get methodologyPlan => 'План тренера';

  @override
  String get planCatalogEmpty => 'Нет упражнений по вашему запросу';

  @override
  String get planCatalogLoadFailed => 'Не удалось загрузить каталог упражнений';

  @override
  String get planEmptyArea => 'Пусто';

  @override
  String get planMoveUp => 'Вверх';

  @override
  String get planMoveDown => 'Вниз';

  @override
  String get planArchivedSuccessfully => 'План в архиве';

  @override
  String get planUnarchivedSuccessfully => 'План восстановлен';

  @override
  String get planImport => 'Импортировать план';

  @override
  String get planImportedSuccessfully => 'План импортирован';

  @override
  String get planImportFailed => 'Не удалось импортировать план';

  @override
  String get planShareFailed => 'Не удалось поделиться планом';
}
