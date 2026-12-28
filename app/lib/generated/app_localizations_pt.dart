// ignore: unused_import
import 'package:intl/intl.dart' as intl;
import 'app_localizations.dart';

// ignore_for_file: type=lint

/// The translations for Portuguese (`pt`).
class AppLocalizationsPt extends AppLocalizations {
  AppLocalizationsPt([String locale = 'pt']) : super(locale);

  @override
  String get appName => 'Vigor';

  @override
  String get appTagline => 'Ex Sapientia Vis';

  @override
  String get navHome => 'Início';

  @override
  String get navActivity => 'Atividade';

  @override
  String get navProfile => 'Perfil';

  @override
  String get storageErrorTitle => 'Vigor - Erro de Armazenamento';

  @override
  String get storageUnavailable => 'Armazenamento Indisponível';

  @override
  String get storageErrorMessage =>
      'Requer armazenamento seguro. Verifica as configurações.';

  @override
  String get signInWithGoogle => 'Entrar com Google';

  @override
  String get signingIn => 'A entrar...';

  @override
  String get failedToInitializeGoogleSignIn =>
      'Falha ao inicializar o Google Sign In';

  @override
  String signInError(String message) {
    return 'Erro de login: $message';
  }

  @override
  String get googleSignInFailed => 'Falha no login do Google';

  @override
  String get failedToGetAuthToken =>
      'Não foi possível obter o token de autenticação';

  @override
  String errorProcessingSignIn(String message) {
    return 'Erro ao processar o login: $message';
  }

  @override
  String get googleSignInInitializing =>
      'O Google Sign In ainda está a inicializar...';

  @override
  String get readyToTrain => 'Pronto para treinar?';

  @override
  String get generateTrainingDescription =>
      'Cria um treino adaptado aos teus objetivos';

  @override
  String get generateTraining => 'Gerar Treino';

  @override
  String get refresh => 'Atualizar';

  @override
  String get logout => 'Sair';

  @override
  String get userDataRefreshed => 'Dados do utilizador atualizados';

  @override
  String get editProfile => 'Editar Perfil';

  @override
  String get settings => 'Configurações';

  @override
  String get other => 'Outros';

  @override
  String get deleteGym => 'Eliminar Ginásio';

  @override
  String deleteGymConfirmation(String name) {
    return 'Eliminar \"$name\"?';
  }

  @override
  String get cancel => 'Cancelar';

  @override
  String get delete => 'Eliminar';

  @override
  String get logoutConfirmation => 'Sair?';

  @override
  String get deleteAccount => 'Eliminar Conta';

  @override
  String get deleteAccountConfirmation =>
      'Eliminar a conta? Não pode ser desfeito.';

  @override
  String get accountDeletedSuccessfully => 'Conta eliminada com sucesso';

  @override
  String get failedToDeleteAccount => 'Falha ao eliminar a conta';

  @override
  String get failedToLoadGyms => 'Falha ao carregar ginásios';

  @override
  String get gymAddedSuccessfully => 'Ginásio adicionado com sucesso';

  @override
  String get failedToAddGym => 'Falha ao adicionar ginásio';

  @override
  String get gymUpdatedSuccessfully => 'Ginásio atualizado com sucesso';

  @override
  String get failedToUpdateGym => 'Falha ao atualizar ginásio';

  @override
  String get gymDeletedSuccessfully => 'Ginásio eliminado com sucesso';

  @override
  String get failedToDeleteGym => 'Falha ao eliminar ginásio';

  @override
  String get birthdate => 'Data de nascimento';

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
  String get injuries => 'Lesões';

  @override
  String get limitations => 'Limitações';

  @override
  String get conditions => 'Condições';

  @override
  String get favorites => 'Favoritos';

  @override
  String get personalDetails => 'Dados Pessoais';

  @override
  String get healthAndGoals => 'Saúde e Objetivos';

  @override
  String get exercises => 'Exercícios';

  @override
  String get equipment => 'Equipamento';

  @override
  String startedDate(String date) {
    return 'Início: $date';
  }

  @override
  String yearLabel(int year) {
    return 'Ano: $year';
  }

  @override
  String get myGyms => 'Ginásios';

  @override
  String get addGym => 'Adicionar Ginásio';

  @override
  String get noGymsAddedYet => 'Nenhum ginásio adicionado';

  @override
  String get addYourFirstGym => 'Adiciona o Teu Primeiro Ginásio';

  @override
  String get removeDefault => 'Remover Padrão';

  @override
  String get setAsDefault => 'Definir como Padrão';

  @override
  String get edit => 'Editar';

  @override
  String get quickActions => 'Ações Rápidas';

  @override
  String get dangerZone => 'Zona de Perigo';

  @override
  String get completeYourProfile => 'Completa o Teu Perfil';

  @override
  String get updateYourProfileInfo => 'Atualiza o teu perfil abaixo.';

  @override
  String get pleaseCompleteProfile => 'Completa o perfil. * = obrigatório.';

  @override
  String get firstName => 'Nome';

  @override
  String get lastName => 'Apelido';

  @override
  String get birthDate => 'Data de Nascimento';

  @override
  String get male => 'Masculino';

  @override
  String get female => 'Feminino';

  @override
  String get selectLanguage => 'Selecionar idioma';

  @override
  String get heightCm => 'Altura (cm)';

  @override
  String get weightKg => 'Peso (kg)';

  @override
  String get required => 'Obrigatório';

  @override
  String get invalid => 'Inválido';

  @override
  String get pleaseSelectBirthDate =>
      'Por favor, seleciona a tua data de nascimento';

  @override
  String get pleaseAddAtLeastOneGoal =>
      'Por favor, adiciona pelo menos um objetivo';

  @override
  String get pleaseSelectLanguage => 'Por favor, seleciona o teu idioma';

  @override
  String get addAGoal => 'Adicionar um objetivo';

  @override
  String get injuryDescription => 'Descrição da lesão';

  @override
  String get year => 'Ano';

  @override
  String get addALimitation => 'Adicionar uma limitação';

  @override
  String get addACondition => 'Adicionar uma condição';

  @override
  String get favoriteExercisesHint => 'ex. agachamentos, elevações, corrida';

  @override
  String get favoriteEquipmentHint => 'ex. halteres, barra, kettlebell';

  @override
  String get saveChanges => 'Guardar Alterações';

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
  String get favoriteExercises => 'Exercícios Favoritos';

  @override
  String get favoriteEquipment => 'Equipamento Favorito';

  @override
  String get favoriteWorkoutTypes => 'Tipos de Treino Preferidos';

  @override
  String get workoutTypeStrength => 'Força';

  @override
  String get workoutTypeStrengthDescription =>
      'Desenvolva força máxima com cargas pesadas e descanso completo';

  @override
  String get workoutTypeSupersets => 'Superséries';

  @override
  String get workoutTypeSupersetsDescription =>
      'Combine músculos opostos em sequência para treino eficiente';

  @override
  String get workoutTypeCircuit => 'Circuito';

  @override
  String get workoutTypeCircuitDescription =>
      'Passe pelas estações com descanso mínimo para condicionamento';

  @override
  String get workoutTypeEmom => 'EMOM';

  @override
  String get workoutTypeEmomDescription =>
      'Cada minuto: complete as repetições e descanse até o próximo minuto';

  @override
  String get workoutTypeAmrap => 'AMRAP';

  @override
  String get workoutTypeAmrapDescription =>
      'Quantas rodadas possíveis dentro do limite de tempo';

  @override
  String get workoutTypeHiit => 'HIIT';

  @override
  String get workoutTypeHiitDescription =>
      'Alterne explosões de alta intensidade com recuperação curta';

  @override
  String get workoutTypeForTime => 'For Time';

  @override
  String get workoutTypeForTimeDescription =>
      'Complete o treino o mais rápido possível';

  @override
  String get workoutTypeEndurance => 'Resistência';

  @override
  String get workoutTypeEnduranceDescription =>
      'Esforço sustentado em intensidade moderada para capacidade aeróbica';

  @override
  String get workoutTypeMobility => 'Mobilidade';

  @override
  String get workoutTypeMobilityDescription =>
      'Melhore a amplitude de movimento e a saúde articular';

  @override
  String get methodologyOptional => 'Metodologia (opcional)';

  @override
  String get trainingTypeOptional => 'Tipo de treino (opcional)';

  @override
  String get trainingTypeAuto => 'Auto';

  @override
  String get trainingTypeFreeWeights => 'Pesos livres';

  @override
  String get trainingTypeMachinesCables => 'Máquinas e cabos';

  @override
  String get trainingTypeBodyweight => 'Peso corporal';

  @override
  String get trainingTypeBands => 'Bandas elásticas';

  @override
  String get trainingTypeSpecial => 'Outro / Especial';

  @override
  String get methodologyAuto => 'Auto';

  @override
  String get goalsOptional => 'Objetivos (opcional)';

  @override
  String get musclesOptional => 'Músculos (opcional)';

  @override
  String get musclesAuto => 'Auto';

  @override
  String get advancedSettings => 'Avançado';

  @override
  String get failedToUpdateProfile => 'Falha ao atualizar o perfil';

  @override
  String get activity => 'Atividade';

  @override
  String get noTrainingsYet => 'Nenhum treino ainda';

  @override
  String get generateFirstTraining =>
      'Cria o primeiro treino a partir de Início';

  @override
  String get noTrainingAvailable => 'Sem treinos. Gera um.';

  @override
  String get availableTrainings => 'Treinos disponíveis';

  @override
  String get pastTrainings => 'Treinos anteriores';

  @override
  String get stale => 'Desatualizado';

  @override
  String get today => 'Hoje';

  @override
  String get yesterday => 'Ontem';

  @override
  String daysAgo(int count) {
    return 'há ${count}d';
  }

  @override
  String get available => 'Disponível';

  @override
  String get completed => 'Concluído';

  @override
  String get completedSingular => 'Concluído';

  @override
  String get noPastTrainings => 'Nenhum treino concluído ainda';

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
  String get failedToLoadTrainings => 'Falha ao carregar treinos';

  @override
  String get startTraining => 'Iniciar Treino';

  @override
  String get cloneTraining => 'Clonar Treino';

  @override
  String get addPartner => 'Adicionar Parceiro';

  @override
  String get shareWithUser => 'Partilhar com Utilizador';

  @override
  String get deleteTraining => 'Eliminar Treino';

  @override
  String get leaveTraining => 'Abandonar Treino';

  @override
  String get reportIssue => 'Reportar problema';

  @override
  String deleteTrainingConfirmation(String name) {
    return 'Eliminar \"$name\"? Não pode ser desfeito.';
  }

  @override
  String leaveTrainingConfirmation(String name) {
    return 'Abandonar \"$name\"? Não o verás mais.';
  }

  @override
  String addPartnerConfirmation(String userName, String trainingName) {
    return 'Adicionar $userName como parceiro a \"$trainingName\"?';
  }

  @override
  String cloneTrainingConfirmation(String name) {
    return 'Clonar \"$name\" para os teus treinos?';
  }

  @override
  String shareTrainingConfirmation(String trainingName, String userName) {
    return 'Partilhar \"$trainingName\" com $userName?';
  }

  @override
  String get trainingDeletedSuccessfully => 'Treino eliminado com sucesso';

  @override
  String get failedToDeleteTraining => 'Falha ao eliminar o treino';

  @override
  String get leftTrainingSuccessfully => 'Treino abandonado com sucesso';

  @override
  String get partnerAddedSuccessfully => 'Parceiro adicionado com sucesso';

  @override
  String get failedToAddPartner => 'Falha ao adicionar parceiro';

  @override
  String get trainingSharedSuccessfully => 'Treino partilhado com sucesso';

  @override
  String get failedToShareTraining => 'Falha ao partilhar o treino';

  @override
  String get trainingCloned => 'Treino clonado';

  @override
  String get failedToCloneTraining => 'Falha ao clonar o treino';

  @override
  String get trainingMarkedAsComplete => 'Treino concluído';

  @override
  String get failedToCompleteTraining => 'Falha ao concluir o treino';

  @override
  String get feedback => 'Feedback';

  @override
  String get feedbackUpdated => 'Feedback atualizado';

  @override
  String get failedToUpdateFeedback => 'Falha ao atualizar o feedback';

  @override
  String get reportSubmitted => 'Relatório enviado';

  @override
  String get failedToSubmitReport => 'Falha ao enviar o relatório';

  @override
  String get shuffleExercise => 'Trocar exercício';

  @override
  String get exerciseShuffled => 'Exercício trocado';

  @override
  String get failedToShuffleExercise => 'Falha ao trocar exercício';

  @override
  String get strategy => 'Estratégia';

  @override
  String get typeSelection => 'Seleção de Tipo';

  @override
  String get progression => 'Progressão';

  @override
  String get constraints => 'Restrições';

  @override
  String get researchApplied => 'Pesquisa Aplicada';

  @override
  String get targetMuscles => 'Músculos Alvo';

  @override
  String get naming => 'Denominação';

  @override
  String get trainingRoutines => 'Treino';

  @override
  String get noEquipment => 'Sem equipamento';

  @override
  String blockNumber(int number) {
    return 'Bloco $number';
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
    return '$count repetições';
  }

  @override
  String weightKgValue(double value) {
    return '$value kg';
  }

  @override
  String get markAsComplete => 'Marcar como Concluído';

  @override
  String get updateFeedback => 'Atualizar Feedback';

  @override
  String get references => 'Referências';

  @override
  String get literature => 'Literatura';

  @override
  String get request => 'Request';

  @override
  String get describeIssue => 'Descreve o problema...';

  @override
  String get submit => 'Enviar';

  @override
  String get close => 'Fechar';

  @override
  String get add => 'Adicionar';

  @override
  String get update => 'Atualizar';

  @override
  String get clone => 'Clonar';

  @override
  String get copySummary => 'Copiar resumo';

  @override
  String get summaryCopied => 'Resumo copiado para a área de transferência';

  @override
  String get routineWarmup => 'Aquecimento';

  @override
  String get routineWork => 'Trabalho';

  @override
  String get routineCooldown => 'Desaquecimento';

  @override
  String get share => 'Partilhar';

  @override
  String get leave => 'Abandonar';

  @override
  String get tapToStart => 'Toca para começar';

  @override
  String get tapWhenDone => 'Toca quando terminar';

  @override
  String get trainingCompleted => 'Treino Concluído!';

  @override
  String greatJobCompleting(String name) {
    return 'Excelente trabalho com $name';
  }

  @override
  String get done => 'Concluído';

  @override
  String get complete => 'Concluir';

  @override
  String routineCounter(int current, int total) {
    return 'Rotina $current/$total';
  }

  @override
  String blockCounter(int current, int total) {
    return 'Bloco $current/$total';
  }

  @override
  String get exitTraining => 'Sair do Treino?';

  @override
  String get whatWouldYouLikeToDo => 'O que fazer?';

  @override
  String get exit => 'Sair';

  @override
  String get continueTraining => 'Continuar';

  @override
  String get stop => 'Parar';

  @override
  String get stopTraining => 'Parar o Treino?';

  @override
  String get stopTrainingConfirm => 'O progresso do temporizador será perdido.';

  @override
  String get failedToMarkComplete => 'Falha ao concluir o treino';

  @override
  String get durationMinutes => 'Duração (minutos)';

  @override
  String get bodyweight => 'Peso corporal';

  @override
  String get gym => 'Ginásio';

  @override
  String get custom => 'Outro';

  @override
  String get noEquipmentBodyweightOnly => 'Apenas peso corporal';

  @override
  String get noGymsDefinedCreateOne => 'Sem ginásios. Cria um no perfil.';

  @override
  String get selectAGym => 'Selecionar um ginásio';

  @override
  String get addEquipment => 'Adicionar Equipamento';

  @override
  String get addEquipmentAvailable => 'Adiciona o teu equipamento disponível';

  @override
  String get includeWarmupCooldown => 'Incluir aquecimento e arrefecimento';

  @override
  String get equipmentPlaceholder => 'ex. Barra, Halteres';

  @override
  String get customPromptOptional => 'Prompt Personalizado (opcional)';

  @override
  String get defaultPrompt => 'Prompt padrão';

  @override
  String get defaultPromptHint =>
      'Orientações fixas adicionadas a cada treino gerado, ex. evitar saltos de alto impacto';

  @override
  String get useDefaultPrompt => 'Usar prompt do perfil';

  @override
  String get noProfilePromptSet =>
      'Nenhum prompt de perfil definido. Adicione um no seu perfil para ativar.';

  @override
  String get focusOnUpperBody => 'ex. Focar na parte superior do corpo';

  @override
  String get trainingPartnersOptional => 'Partner';

  @override
  String get generatingTraining => 'A gerar o teu treino...';

  @override
  String get thisMayTakeAMoment => 'Isto pode demorar um momento';

  @override
  String generationFailedRetrying(int attempt) {
    return 'Geração falhou, tentativa #$attempt...';
  }

  @override
  String get trainingGeneratedSuccessfully => 'Treino gerado com sucesso!';

  @override
  String get failedToGenerateTraining => 'Falha ao gerar o treino';

  @override
  String get generationAlreadyInProgress =>
      'Um treino já está a ser gerado. Aguarda que termine.';

  @override
  String get stillGenerating => 'O teu treino ainda está a ser gerado...';

  @override
  String get generate => 'Gerar';

  @override
  String get generationStepAnalyzeRecovery =>
      'Analisando dados de recuperação...';

  @override
  String get generationStepReviewHistory => 'Revisando histórico de treinos...';

  @override
  String get generationStepCheckConstraints => 'Verificando restrições...';

  @override
  String get generationStepPickType => 'Escolhendo tipo de treino...';

  @override
  String get generationStepPickStrategy => 'Escolhendo estratégia...';

  @override
  String get generationStepSelectExercises => 'Selecionando exercícios...';

  @override
  String get generationStepProgramLoad => 'Programando séries e repetições...';

  @override
  String get generationStepWriteCopy => 'Escrevendo detalhes da sessão...';

  @override
  String get generationStepStructure => 'Finalizando...';

  @override
  String get generationStepDeriveParams => 'Planejando sua sessão...';

  @override
  String get generationStepTargetMuscles => 'Definindo músculos-alvo...';

  @override
  String get editGym => 'Editar Ginásio';

  @override
  String get gymName => 'Nome do Ginásio';

  @override
  String get gymNamePlaceholder => 'ex. Ginásio Casa, Holmes Place';

  @override
  String get availableWeights => 'Pesos Disponíveis';

  @override
  String get availableWeightsHint =>
      'Configura as opções de peso para os modificadores com peso neste ginásio.';

  @override
  String get noEquipmentAddedYet => 'Nenhum equipamento adicionado';

  @override
  String get pleaseEnterGymName => 'Por favor, insere o nome do ginásio';

  @override
  String get addAllEquipment => 'Adicionar Tudo';

  @override
  String get failedToLoadEquipment => 'Falha ao carregar equipamentos';

  @override
  String get selectUser => 'Selecionar Utilizador';

  @override
  String get searchByName => 'Pesquisar por nome';

  @override
  String get noUsersAvailable => 'Nenhum utilizador disponível';

  @override
  String get noMatchingUsers => 'Nenhum utilizador correspondente';

  @override
  String get noMatchingEquipment => 'Nenhum equipamento correspondente';

  @override
  String get instructions => 'Instruções';

  @override
  String get howWasYourTraining => 'Como foi o teu treino?';

  @override
  String get anyAdditionalComments => 'Algum comentário adicional?';

  @override
  String get actualDuration => 'Duração real (min)';

  @override
  String get performedValues => 'Valores realizados';

  @override
  String get notPerformed => 'Não realizado';

  @override
  String get repsLabel => 'Repetições';

  @override
  String get durationSecondsLabel => 'Duração (s)';

  @override
  String get impossible => 'Não consigo';

  @override
  String get tooHard => 'Muito difícil';

  @override
  String get ok => 'OK';

  @override
  String get easy => 'Fácil';

  @override
  String get tooEasy => 'Muito fácil';

  @override
  String get flag => 'Sinalizar';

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
    return 'Próximo: $name';
  }

  @override
  String get rest => 'Descanso';

  @override
  String get upcoming => 'Próximos';

  @override
  String get yourProgress => 'Seu progresso';

  @override
  String trainingsCompleted(int count) {
    return '$count treinos concluídos';
  }

  @override
  String get completedTrainings => 'treinos concluídos';

  @override
  String get partneredTrainings => 'treinos em parceria';

  @override
  String get muscleActivity => 'Atividade muscular';

  @override
  String get failedToLoadProgress => 'Falha ao carregar progresso';

  @override
  String get noProgressYet => 'Complete treinos para ver seu progresso';

  @override
  String get calibration => 'Calibração';

  @override
  String get calibrationAutoOnlyHint =>
      'Durante a calibração, apenas a geração automática de treinos está disponível — ainda podes adicionar um parceiro, alterar a duração ou escolher o teu ginásio e equipamento';

  @override
  String get calibrationGlobal => 'Global';

  @override
  String get calibrationNeeded =>
      'Complete seu primeiro treino para que o Vigor calibre as recomendações ao seu nível';

  @override
  String get calibrationDescription =>
      'Durante a calibração, a plataforma coleta dados dos seus feedbacks para fazer uma avaliação inicial do seu estado físico e nível';

  @override
  String get calibrationInProgress =>
      'Seus treinos ficam mais inteligentes a cada sessão';

  @override
  String get calibrationTrainingNote =>
      'Este treino pode não corresponder totalmente aos seus objetivos — o sistema ainda está aprendendo seu nível e prioriza a variedade de movimentos para construir um perfil completo';

  @override
  String calibrationMusclesLearned(int calibrated, int total) {
    return '$calibrated/$total grupos musculares calibrados';
  }

  @override
  String get capabilities => 'Capacidades';

  @override
  String get muscleHeatMap => 'Mapa de Calor Muscular';

  @override
  String get heatResting => 'Em repouso';

  @override
  String get heatRecovered => 'Recuperado';

  @override
  String get heatActive => 'Ativo';

  @override
  String get heatWarm => 'Quente';

  @override
  String get heatHot => 'Intenso';

  @override
  String get noTrainingsCompletedYet => 'Comece a treinar para ver algo aqui';

  @override
  String get theme => 'Tema';

  @override
  String get themeAuto => 'Auto';

  @override
  String get themeLight => 'Claro';

  @override
  String get themeDark => 'Escuro';

  @override
  String get themeAutoDescription => 'Seguir configurações do sistema';

  @override
  String get appearance => 'Aparência';

  @override
  String get trainingDefaults => 'Padrões';

  @override
  String get defaultDuration => 'Duração do Treino';

  @override
  String get warmupCooldown => 'Aquecimento e arrefecimento';

  @override
  String get timer => 'Temporizador';

  @override
  String get intervalJingle => 'Apito na troca de intervalo';

  @override
  String get duckOtherAudio => 'Baixar outro áudio';

  @override
  String get duckOtherAudioDescription =>
      'Reduz o volume de música e outros apps durante o apito';

  @override
  String get liveTimerNotification => 'Notificação de timer ao vivo';

  @override
  String get liveTimerNotificationDescription =>
      'Exibe o tempo decorrido e controles na barra de status durante o treino';

  @override
  String get goalHypertrophy => 'Hipertrofia';

  @override
  String get goalHypertrophyDescription =>
      'Aumente a massa muscular com treino de resistência';

  @override
  String get goalFatLoss => 'Perda de Gordura';

  @override
  String get goalFatLossDescription =>
      'Queime calorias e reduza gordura com treinos intensos';

  @override
  String get goalToning => 'Tonificação';

  @override
  String get goalToningDescription =>
      'Desenvolva músculos definidos e uma aparência atlética';

  @override
  String get goalPosture => 'Postura';

  @override
  String get goalPostureDescription =>
      'Fortaleça costas e core para melhor alinhamento';

  @override
  String get goalRehabilitation => 'Reabilitação';

  @override
  String get goalRehabilitationDescription =>
      'Exercícios seguros e controlados para recuperação de lesões';

  @override
  String get goalWellness => 'Bem-estar';

  @override
  String get goalWellnessDescription =>
      'Treinos equilibrados para saúde e alívio do stress';

  @override
  String get goalFlexibility => 'Flexibilidade';

  @override
  String get goalFlexibilityDescription =>
      'Melhore a amplitude de movimento com alongamentos e mobilidade';

  @override
  String get goalSports => 'Desempenho Desportivo';

  @override
  String get goalSportsDescription =>
      'Melhore a capacidade atlética com treino de potência e agilidade';

  @override
  String get lastSevenDays => 'Últimos 7 dias';

  @override
  String get trainingPlan => 'Plano de Treino';

  @override
  String get sessionsPerWeek => 'Sessões por semana';

  @override
  String get sessionDuration => 'Duração da sessão';

  @override
  String get preferredTime => 'Horário preferido';

  @override
  String get recommendedTime => 'Horário recomendado';

  @override
  String get methodologyMix => 'Mix de metodologias';

  @override
  String get pastWeeks => 'Semanas anteriores';

  @override
  String get weeklyTarget => 'Meta Semanal';

  @override
  String daysLeft(int count) {
    return '$count dias restantes';
  }

  @override
  String get recommended => 'Recomendado';

  @override
  String get duration => 'Duração';

  @override
  String get familyHorizontalPush => 'Empurrar';

  @override
  String get familyHorizontalPull => 'Puxar';

  @override
  String get familyVerticalPush => 'Press vertical';

  @override
  String get familyVerticalPull => 'Barra fixa';

  @override
  String get familySquat => 'Agachamento';

  @override
  String get familyHinge => 'Dobradiça';

  @override
  String get familyCore => 'Core';

  @override
  String get familyCarry => 'Transporte';

  @override
  String get familyCardio => 'Cardio';

  @override
  String get familyMobility => 'Mobilidade';

  @override
  String get familyBalance => 'Equilíbrio';

  @override
  String get trainingQuality => 'O que achou deste treino?';

  @override
  String get trainingQualityHint =>
      'Nos ajuda a avaliar a qualidade do treino gerado';

  @override
  String get qualityReasonHint => 'O que poderia ser melhorado?';

  @override
  String get good => 'Bom';

  @override
  String get bad => 'Ruim';

  @override
  String get loadingMsg1 => 'Analisando seu perfil...';

  @override
  String get loadingMsg2 => 'Selecionando exercícios...';

  @override
  String get loadingMsg3 => 'Montando sua rotina...';

  @override
  String get loadingMsg4 => 'Calculando volume de treino...';

  @override
  String get loadingMsg5 => 'Otimizando intervalos de descanso...';

  @override
  String get loadingMsg6 => 'Consultando pesquisas...';

  @override
  String get loadingMsg7 => 'Equilibrando grupos musculares...';

  @override
  String get loadingMsg8 => 'Criando caminho de progressão...';

  @override
  String get loadingMsg9 => 'Ajustando a intensidade...';

  @override
  String get loadingMsg10 => 'Revisando padrões de movimento...';

  @override
  String get loadingMsg11 => 'Avaliando necessidades de recuperação...';

  @override
  String get loadingMsg12 => 'Escolhendo variações de exercício...';

  @override
  String get loadingMsg13 => 'Estruturando blocos de treino...';

  @override
  String get loadingMsg14 => 'Definindo intervalos de trabalho...';

  @override
  String get loadingMsg15 => 'Aplicando ciência do exercício...';

  @override
  String get loadingMsg16 => 'Planejando aquecimento...';

  @override
  String get loadingMsg18 => 'Avaliando distribuição de carga...';

  @override
  String get loadingMsg19 => 'Personalizando sua sessão...';

  @override
  String get loadingMsg20 => 'Quase pronto...';

  @override
  String loadingMsgGoal(String goal) {
    return 'Otimizando para $goal...';
  }

  @override
  String get loadingMsgInjuries => 'Adaptando às suas lesões...';

  @override
  String get loadingMsgFavorites => 'Priorizando seus exercícios favoritos...';

  @override
  String get loadingMsgConditions => 'Adaptando às suas condições...';

  @override
  String loadingMsgMethodology(String methodology) {
    return 'Criando sessão de $methodology...';
  }

  @override
  String loadingMsgType(String type) {
    return 'Treinando com $type...';
  }

  @override
  String get loadingMsgPartners => 'Coordenando treino em dupla...';

  @override
  String loadingMsgGym(String gym) {
    return 'Carregando equipamentos de $gym...';
  }

  @override
  String get loadingMsgHistory => 'Analisando suas sessões recentes...';

  @override
  String get loadingRetryMsg1 => 'hmm, não saiu bem — tentando de novo';

  @override
  String get loadingRetryMsg2 => 'deixa eu tentar de novo...';

  @override
  String get loadingRetryMsg3 => 'não rolou — mais uma tentativa';

  @override
  String get loadingRetryMsg4 => 'mais uma tentativa, um momento';

  @override
  String get loadingRetryMsg5 => 'oops, recalibrando...';

  @override
  String get loadingRetryMsg6 => 'quase lá — tentando de novo';

  @override
  String nSelected(int count) {
    return '$count selecionados';
  }

  @override
  String deleteSelectedTrainings(int count) {
    return 'Excluir $count treinos?';
  }

  @override
  String get trainingsDeletedSuccessfully => 'Treinos excluídos com sucesso';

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
  String get pendingFeedbacks => 'Feedbacks pendentes';

  @override
  String get pendingFeedbacksDescription =>
      'Alguns dos seus treinos estão marcados como concluídos mas não têm o seu feedback. O feedback ajuda a melhorar as recomendações para os seus futuros treinos.';

  @override
  String get equipmentPartner => 'Parceiro';

  @override
  String get equipmentBalanceBoard => 'Prancha de Equilíbrio';

  @override
  String get equipmentBand => 'Banda';

  @override
  String get equipmentBarbell => 'Barra';

  @override
  String get equipmentBench => 'Banco';

  @override
  String get equipmentBox => 'Caixa';

  @override
  String get equipmentBosuBall => 'Bosu Ball';

  @override
  String get equipmentCable => 'Polia';

  @override
  String get equipmentDipStation => 'Estação de Mergulho';

  @override
  String get equipmentDumbbell => 'Halter';

  @override
  String get equipmentEllipticalMachine => 'Elíptico';

  @override
  String get equipmentEzBarbell => 'Barra EZ';

  @override
  String get equipmentHammer => 'Martelo';

  @override
  String get equipmentKettlebell => 'Kettlebell';

  @override
  String get equipmentMedicineBall => 'Bola Medicinal';

  @override
  String get equipmentOlympicBarbell => 'Barra Olímpica';

  @override
  String get equipmentPullUpBar => 'Barra Fixa';

  @override
  String get equipmentResistanceBand => 'Banda de Resistência';

  @override
  String get equipmentRings => 'Argolas';

  @override
  String get equipmentRoller => 'Rolo';

  @override
  String get equipmentRope => 'Corda';

  @override
  String get equipmentRowingMachine => 'Remo Ergométrico';

  @override
  String get equipmentSkiergMachine => 'SkiErg';

  @override
  String get equipmentSmithMachine => 'Smith Machine';

  @override
  String get equipmentStabilityBall => 'Bola Suíça';

  @override
  String get equipmentStationaryBike => 'Bicicleta Ergométrica';

  @override
  String get equipmentStepmillMachine => 'Escada Infinita';

  @override
  String get equipmentTire => 'Pneu';

  @override
  String get equipmentTreadmill => 'Esteira';

  @override
  String get equipmentTrapBar => 'Barra Hexagonal';

  @override
  String get equipmentTrx => 'TRX';

  @override
  String get equipmentUpperBodyErgometer => 'Ergômetro de Braço';

  @override
  String get equipmentWheelRoller => 'Roda Abdominal';

  @override
  String get muscleChest => 'Peito';

  @override
  String get muscleBack => 'Costas';

  @override
  String get muscleShoulders => 'Ombros';

  @override
  String get muscleArms => 'Braços';

  @override
  String get muscleCore => 'Core';

  @override
  String get muscleGlutes => 'Glúteos';

  @override
  String get muscleLegs => 'Pernas';

  @override
  String get modifierWeightedVest => 'Colete com Peso';

  @override
  String get modifierParallettes => 'Paralelas Baixas';

  @override
  String get modifierAnkleWeights => 'Pesos de Tornozelo';

  @override
  String get modifierDipBelt => 'Cinto de Lastro';

  @override
  String get modifierPushUpBars => 'Barras para Flexões';

  @override
  String get modifierResistanceBands => 'Bandas de Resistência';

  @override
  String get modifierWeight => 'Peso';

  @override
  String get modifierWristWeights => 'Pesos de pulso';

  @override
  String get healthData => 'Dados de saúde';

  @override
  String get healthConnected => 'Conectado';

  @override
  String get healthSynchronizing => 'Sincronizando...';

  @override
  String get healthSynchronized => 'Sincronizado';

  @override
  String get healthSynchronize => 'Sincronizar agora';

  @override
  String get healthNotConnected => 'Não conectado';

  @override
  String get healthNativeOnly => 'Disponível no iOS e Android';

  @override
  String healthBuildingBaselines(int days) {
    return 'Criando suas referências pessoais ($days/14 dias)';
  }

  @override
  String get healthSyncNoData =>
      'Nenhum dado de saúde encontrado no dispositivo';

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
    return '$metrics métricas · $sessions sessões';
  }

  @override
  String get healthBackend => 'Backend';

  @override
  String healthBackendData(int days, int sessions) {
    return '$days dias · $sessions sessões';
  }

  @override
  String healthDateRange(String from, String to) {
    return '$from – $to';
  }

  @override
  String get healthDisconnect => 'Desconectar e excluir dados';

  @override
  String get healthDisconnectConfirmation =>
      'Desconectar dados de saúde? Todos os dados sincronizados serão excluídos. Esta ação não pode ser desfeita.';

  @override
  String get healthDisconnectedSuccessfully => 'Dados de saúde desconectados';

  @override
  String get failedToDisconnectHealth => 'Falha ao desconectar dados de saúde';

  @override
  String get healthConnect => 'Conectar';

  @override
  String get healthMetrics => 'Dados de Saúde';

  @override
  String get healthAdjustment => 'Ajuste de saúde';

  @override
  String get healthPermissionsTitle => 'Conecte seu wearable';

  @override
  String get healthPermissionsDescription =>
      'O Vigor lê seus dados de saúde para personalizar seus treinos. Melhores dados de sono, recuperação e atividade significam recomendações mais inteligentes.';

  @override
  String get healthPermissionsReadOnly =>
      'Altura e peso sincronizados com Saúde';

  @override
  String get healthPermissionsSleep => 'Duração e fases do sono';

  @override
  String get healthPermissionsHrv =>
      'Variabilidade da frequência cardíaca (VFC)';

  @override
  String get healthPermissionsRhr => 'Frequência cardíaca em repouso';

  @override
  String get healthPermissionsSteps => 'Passos diários';

  @override
  String get healthPermissionsWorkouts =>
      'Sessões de treino e frequência cardíaca';

  @override
  String get healthPermissionsGrant => 'Conectar dados de saúde';

  @override
  String get healthPermissionsSkip => 'Agora não';

  @override
  String get healthPermissionsGranted => 'Dados de saúde conectados';

  @override
  String get healthPermissionsDenied => 'As permissões não foram concedidas';

  @override
  String get healthOnboardingTitle => 'Conecte seu wearable';

  @override
  String get healthOnboardingDescription =>
      'Conecte seus dados de saúde e o Vigor adaptará seu treino ao seu sono, recuperação e atividade.';

  @override
  String get healthOnboardingConnect => 'Conectar';

  @override
  String get healthOnboardingDismiss => 'Talvez depois';

  @override
  String get readinessTitle => 'Prontidão de hoje';

  @override
  String get readinessGreen => 'Treine hoje!';

  @override
  String get readinessYellow => 'Pega leve hoje';

  @override
  String get readinessRed => 'Descanse, você está esgotado';

  @override
  String get readinessWellDone => 'Muito bem hoje!';

  @override
  String get readinessSummaryWellDoneGreen =>
      'Muito bem: o treino de hoje já está feito e a recuperação está sólida.';

  @override
  String get readinessSummaryWellDoneYellow =>
      'Muito bem: o treino de hoje já está feito. A recuperação ainda não está completa.';

  @override
  String get readinessSummaryWellDoneRed =>
      'Muito bem: o treino de hoje já está feito. A recuperação está baixa, descanse agora.';

  @override
  String get readinessMetricSleep => 'Sono';

  @override
  String get readinessMetricHrv => 'HRV';

  @override
  String get readinessMetricRestingHr => 'FC em repouso';

  @override
  String get readinessMetricBaseline => 'Referência';

  @override
  String get readinessMetricAvg7Days => 'Média 7 dias';

  @override
  String get readinessMetricLoad => 'Carga recente';

  @override
  String get readinessLoadVigor => 'Sessões Vigor';

  @override
  String get readinessLoadExternal => 'Atividades externas';

  @override
  String get readinessLast3Days => 'Últimos 3 dias';

  @override
  String get readinessLast7Days => 'Últimos 7 dias';

  @override
  String get readinessSummaryGreen =>
      'Você está pronto para treinar hoje — a recuperação está sólida.';

  @override
  String readinessSummaryGreenDriver(String driver) {
    return 'Você está pronto para treinar hoje, embora $driver.';
  }

  @override
  String get readinessSummaryYellow =>
      'Pegue leve hoje: a recuperação não está completa.';

  @override
  String readinessSummaryYellowDriver(String driver) {
    return 'Pegue leve hoje: $driver.';
  }

  @override
  String get readinessSummaryRed =>
      'Melhor descansar hoje: a recuperação não é suficiente.';

  @override
  String readinessSummaryRedDriver(String driver) {
    return 'Melhor descansar hoje: $driver.';
  }

  @override
  String get readinessDriverSleepMild => 'o sono foi um pouco curto';

  @override
  String get readinessDriverSleepStrong => 'você dormiu mal';

  @override
  String get readinessDriverHrvMild =>
      'a variabilidade cardíaca está um pouco baixa';

  @override
  String get readinessDriverHrvStrong => 'a variabilidade cardíaca está baixa';

  @override
  String get readinessDriverRhrMild =>
      'a frequência cardíaca em repouso está um pouco alta';

  @override
  String get readinessDriverRhrStrong =>
      'a frequência cardíaca em repouso está alta';

  @override
  String get readinessDriverLoad => 'a carga dos últimos dias foi exigente';

  @override
  String get healthInstallHcTitle => 'Health Connect necessário';

  @override
  String get healthInstallHcDescription =>
      'O Health Connect é necessário para sincronizar os dados do seu wearable. Instale-o pela Play Store.';

  @override
  String get healthInstallHc => 'Instalar Health Connect';

  @override
  String get heartRate => 'Frequência cardíaca';

  @override
  String get avgHr => 'FC méd';

  @override
  String get maxHr => 'FC máx';

  @override
  String get bpm => 'bpm';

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
  String get healthDailySleep => 'Sono';

  @override
  String get healthDailyRestingHr => 'FC em repouso';

  @override
  String get healthDailyHrv => 'VFC';

  @override
  String get healthDailySteps => 'Passos';

  @override
  String get healthDailyCalories => 'Calorias';

  @override
  String get healthDailyNoData => 'Sem dados de saúde';

  @override
  String get externalWorkout => 'Treino externo';

  @override
  String get exerciseTypeRunning => 'Corrida';

  @override
  String get exerciseTypeWalking => 'Caminhada';

  @override
  String get exerciseTypeBiking => 'Ciclismo';

  @override
  String get exerciseTypeYoga => 'Yoga';

  @override
  String get exerciseTypeSwimming => 'Natação';

  @override
  String get exerciseTypeHiking => 'Trilha';

  @override
  String get exerciseTypeStrengthTraining => 'Treino de força';

  @override
  String get exerciseTypeFunctionalStrengthTraining => 'Treino funcional';

  @override
  String get exerciseTypeTraditionalStrengthTraining => 'Treino de força';

  @override
  String get exerciseTypeRunningTreadmill => 'Esteira';

  @override
  String get exerciseTypeBikingStationary => 'Bicicleta ergométrica';

  @override
  String get exerciseTypeWalkingTreadmill => 'Caminhada na esteira';

  @override
  String get exerciseTypeRowing => 'Remo';

  @override
  String get exerciseTypePilates => 'Pilates';

  @override
  String get exerciseTypeDancing => 'Dança';

  @override
  String get exerciseTypeElliptical => 'Elíptico';

  @override
  String get exerciseTypeStairClimbing => 'Escada';

  @override
  String get exerciseTypeOther => 'Treino';

  @override
  String get appLogs => 'Logs do app';

  @override
  String get viewLogs => 'Ver logs';

  @override
  String get exportLogs => 'Exportar logs';

  @override
  String get clearLogs => 'Limpar logs';

  @override
  String get noLogsYet => 'Nenhum log registrado';

  @override
  String get logsCleared => 'Logs limpos';

  @override
  String logEntries(int count) {
    return '$count entradas de log';
  }

  @override
  String get generateSession => 'Gerar Sessão';

  @override
  String get flowSession => 'Sessão Flow';

  @override
  String get flowSessionDescription =>
      'Yoga, alongamento e mobilidade para recuperação e bem-estar';

  @override
  String get loadingMsgFlow1 =>
      'Identificando os músculos treinados recentemente...';

  @override
  String get loadingMsgFlow2 => 'Projetando o teu fluxo de recuperação...';

  @override
  String get loadingMsgFlow3 =>
      'Selecionando posturas para a tua mobilidade...';

  @override
  String get loadingMsgFlow4 => 'Verificando movimentos seguros para lesões...';

  @override
  String get loadingMsgFlow5 =>
      'Criando a tua sequência de movimento consciente...';

  @override
  String get noFlowSessionsYet => 'Nenhuma sessão flow ainda';

  @override
  String get generateFirstFlow =>
      'Gera a tua primeira sessão flow para começar a recuperar e alongar.';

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
  String get trajectory => 'Trajetória';

  @override
  String get refine => 'Refinar';

  @override
  String get refineDescription =>
      'Descreve o que mudar. Tudo o resto fica igual.';

  @override
  String get refinePromptHint =>
      'ex.: Substitui os agachamentos por elevações, torna-o mais curto';

  @override
  String get aiUnavailableDuringCalibration =>
      'Ainda não disponível — as funções de IA são desbloqueadas após a conclusão da calibração';

  @override
  String get failedToRefineTraining => 'Falha ao refinar o treino';

  @override
  String get stack => 'Pilha';

  @override
  String get parentTraining => 'Treino pai';

  @override
  String get childTraining => 'Treino filho';

  @override
  String get gymPrompt => 'Prompt da academia';

  @override
  String get gymPromptHint =>
      'Orientações fixas para esta academia, ex. começar com 5 minutos na esteira';

  @override
  String get useGymPrompt => 'Usar prompt da academia';

  @override
  String get muscleChallengeTitle => 'Quanto cada músculo foi exigido?';

  @override
  String get muscleChallengeBarely => 'Pouco';

  @override
  String get muscleChallengeRight => 'Na medida';

  @override
  String get muscleChallengeLimit => 'No limite';

  @override
  String get jointPainTitle => 'Algo doeu?';

  @override
  String get stillSoreTitle => 'Ainda dolorido da última sessão?';

  @override
  String finalizationRetryMessage(String reason, String node, int attempt) {
    return 'Verificação final falhou: $reason. Reiniciando a partir de $node (tentativa $attempt)...';
  }

  @override
  String get finalizationReasonConflict =>
      'um risco sinalizado não é mitigado no programa';

  @override
  String get finalizationReasonAdherence =>
      'um elemento explícito do seu pedido está ausente ou contradito';

  @override
  String get finalizationReasonCopyTruth =>
      'a descrição afirma algo que o programa não contém';

  @override
  String get finalizationReasonCoherence =>
      'a estrutura da sessão é incoerente';

  @override
  String get finalizationReasonGate =>
      'o programa viola uma restrição rígida (equipamento, exclusão ou contraindicação)';

  @override
  String get generationNodeDeriveParams => 'planejamento do pedido';

  @override
  String get generationNodeAnalyzeRecovery => 'análise de recuperação';

  @override
  String get generationNodeReviewHistory => 'revisão do histórico';

  @override
  String get generationNodeCheckConstraints => 'verificação de restrições';

  @override
  String get generationNodePickType => 'escolha do tipo';

  @override
  String get generationNodePickStrategy => 'escolha da estratégia';

  @override
  String get generationNodeTargetMuscles => 'definição de músculos';

  @override
  String get generationNodeSelectExercises => 'seleção de exercícios';

  @override
  String get generationNodeProgramLoad => 'programação de carga';

  @override
  String get generationNodeWriteCopy => 'descrição da sessão';

  @override
  String get sessionModeMobility => 'Mobilidade';

  @override
  String get signInWithEmail => 'Entrar com e-mail';

  @override
  String get createAccount => 'Criar conta';

  @override
  String get haveAuthLink => 'Tenho um link de um e-mail';

  @override
  String get emailLabel => 'E-mail';

  @override
  String get passwordLabel => 'Senha';

  @override
  String get confirmPasswordLabel => 'Confirmar senha';

  @override
  String get currentPasswordLabel => 'Senha atual';

  @override
  String get newPasswordLabel => 'Nova senha';

  @override
  String get signInAction => 'Entrar';

  @override
  String get forgotPassword => 'Esqueceu a senha?';

  @override
  String get invalidCredentials => 'E-mail ou senha não reconhecidos.';

  @override
  String get passwordLengthRule => 'Use de 12 a 128 caracteres.';

  @override
  String get passwordMismatch => 'As senhas não coincidem.';

  @override
  String get passwordEqualsEmail => 'A senha deve diferir do nome do e-mail.';

  @override
  String get invalidEmail => 'Insira um e-mail válido.';

  @override
  String get checkMailTitle => 'Verifique seu e-mail';

  @override
  String get checkMailBody =>
      'Se o endereço pode receber e-mail, uma mensagem está a caminho. Abra o link para continuar.';

  @override
  String get resendEmail => 'Enviar novamente';

  @override
  String get resendSent =>
      'Pedido enviado. Aguarde alguns minutos antes de pedir de novo.';

  @override
  String get resetPasswordTitle => 'Redefinir senha';

  @override
  String get sendResetLink => 'Enviar link de redefinição';

  @override
  String get backToSignIn => 'Voltar ao login';

  @override
  String get verifyEmailTitle => 'Verifique seu e-mail';

  @override
  String get verifyEmailBody =>
      'Toque no botão para confirmar este endereço e concluir a criação da conta.';

  @override
  String get verifyEmailAction => 'Verificar e-mail';

  @override
  String get verifyEmailDone => 'E-mail verificado. Entre para continuar.';

  @override
  String get alreadyRegisteredNotice =>
      'Este endereço já tem uma conta. Entre em vez disso.';

  @override
  String get resetLinkBody =>
      'Escolha uma nova senha. Todas as sessões serão encerradas.';

  @override
  String get resetPasswordAction => 'Definir nova senha';

  @override
  String get resetPasswordDone => 'Senha atualizada. Entre com a nova senha.';

  @override
  String get authLinkInvalid =>
      'Este link é inválido ou expirou. Solicite um novo.';

  @override
  String get pasteLinkTitle => 'Colar o link';

  @override
  String get pasteLinkHint => 'Link do e-mail';

  @override
  String get pasteLinkAction => 'Abrir link';

  @override
  String get pasteLinkInvalid => 'Isso não parece um link de e-mail do Vigor.';

  @override
  String get showPassword => 'Mostrar senha';

  @override
  String get hidePassword => 'Ocultar senha';

  @override
  String get accountSection => 'Conta';

  @override
  String get signInMethods => 'Métodos de login';

  @override
  String get methodGoogle => 'Google';

  @override
  String get methodEmailPassword => 'E-mail e senha';

  @override
  String get verifiedLabel => 'Verificado';

  @override
  String get noPasswordSet => 'Nenhuma senha definida';

  @override
  String get passwordSet => 'Senha definida';

  @override
  String get setPasswordAction => 'Definir senha';

  @override
  String get changePasswordAction => 'Alterar senha';

  @override
  String get linkGoogleAction => 'Vincular Google';

  @override
  String get googleLinked => 'Google vinculado.';

  @override
  String get linkDifferentEmailTitle => 'Endereço de e-mail diferente';

  @override
  String linkDifferentEmailBody(String googleEmail, String accountEmail) {
    return 'A conta Google usa $googleEmail, enquanto esta conta usa $accountEmail. Vincular mesmo assim?';
  }

  @override
  String get linkGoogleConflict =>
      'Essa conta Google está vinculada a outra conta.';

  @override
  String get freshSignInRequired =>
      'Entre novamente e defina sua senha em seguida.';

  @override
  String get passwordUpdated => 'Senha atualizada.';

  @override
  String get genericAuthError => 'Algo deu errado. Tente novamente.';

  @override
  String get registrationsDisabled =>
      'Os registos estão fechados. Entra com uma conta existente.';

  @override
  String get identitiesLoadError =>
      'Não foi possível carregar os métodos de login.';

  @override
  String get retryAction => 'Tentar novamente';

  @override
  String get linkGoogleConfirmAction => 'Vincular mesmo assim';

  @override
  String get overrideValues => 'Editar valores realizados';

  @override
  String get revertOverride => 'Reverter';

  @override
  String get revertAllOverrides => 'Reverter tudo';

  @override
  String get ratingRefersToProposed =>
      'Avalie a dose proposta inicialmente, não a realizada.';

  @override
  String proposedDose(String dose) {
    return 'Proposta: $dose';
  }

  @override
  String performedDose(String dose) {
    return 'Realizada: $dose';
  }

  @override
  String get plansTitle => 'Planos do treinador';

  @override
  String get addPlan => 'Adicionar plano';

  @override
  String get noPlansYet => 'Ainda sem planos';

  @override
  String get planArchived => 'Arquivado';

  @override
  String get planArchive => 'Arquivar';

  @override
  String get planUnarchive => 'Restaurar';

  @override
  String planNextDay(String label) {
    return 'Seguinte: $label';
  }

  @override
  String planDaysCount(int count) {
    return '$count dias';
  }

  @override
  String get planBuilderTitle => 'Novo plano';

  @override
  String get planEditTitle => 'Editar plano';

  @override
  String get planName => 'Nome do plano';

  @override
  String get planNamePlaceholder => 'ex. Bloco de força A';

  @override
  String get planAddDay => 'Adicionar dia';

  @override
  String get planRemoveDay => 'Remover dia';

  @override
  String get planDayLabel => 'Rótulo do dia';

  @override
  String get planDayLabelPlaceholder => 'ex. Pernas';

  @override
  String get planWorkArea => 'Trabalho';

  @override
  String get planAddWorkSection => 'Adicionar seção de trabalho';

  @override
  String get planWorkSectionLabel => 'Rótulo da seção (opcional)';

  @override
  String get planAddBlock => 'Adicionar bloco';

  @override
  String get planBlockRepeats => 'Repetições do bloco';

  @override
  String get planBlockRestSeconds => 'Descanso entre repetições (s, opcional)';

  @override
  String get planAddExercise => 'Adicionar exercício';

  @override
  String get planAddAlternative => 'Adicionar alternativa (OU)';

  @override
  String get planAlternativeOr => 'ou';

  @override
  String get planRemove => 'Remover';

  @override
  String get planWeightOptional => 'Peso prescrito (kg, opcional)';

  @override
  String get planRestOptionalSeconds =>
      'Descanso após o exercício (s, opcional)';

  @override
  String get planRecapTitle => 'Resumo do plano';

  @override
  String get planRecapEdit => 'Voltar a editar';

  @override
  String get planConfirmSave => 'Confirmar e salvar';

  @override
  String get planSaved => 'Plano salvo';

  @override
  String get planSaveFailed => 'Falha ao salvar o plano';

  @override
  String get planValidationName => 'Dê um nome ao plano';

  @override
  String get planValidationDayEmpty =>
      'Cada dia precisa de pelo menos um bloco';

  @override
  String get planValidationBlockEmpty =>
      'Cada bloco precisa de pelo menos um exercício';

  @override
  String get planValidationDose =>
      'Defina repetições ou duração para cada exercício';

  @override
  String get planRestByVigor => 'Descanso definido pelo Vigor';

  @override
  String get planMode => 'Plano';

  @override
  String get planSelectPlan => 'Plano do treinador';

  @override
  String get planNoPlansAvailable =>
      'Sem planos ativos. Crie um no seu perfil.';

  @override
  String get planSelectDay => 'Dia';

  @override
  String planProposedDay(String label) {
    return 'Proposto: $label';
  }

  @override
  String get planPostponeTitle => 'Adiar este dia do plano?';

  @override
  String planPostponeMessage(int score) {
    return 'A prontidão está baixa ($score). O dia do plano continua na fila: hoje tente uma sessão personalizada ou mobilidade.';
  }

  @override
  String get planPostponeCustom => 'Sessão personalizada';

  @override
  String get planPostponeMobility => 'Mobilidade';

  @override
  String get planDeviationsTitle => 'Desvios do plano';

  @override
  String planDeviationSubstitute(String exercise, String replacement) {
    return '$exercise substituído por $replacement';
  }

  @override
  String planDeviationSkip(String exercise) {
    return '$exercise ignorado';
  }

  @override
  String planDeviationSwap(String exercise, String replacement) {
    return '$exercise trocado por $replacement';
  }

  @override
  String get planDeviationReasonEquipment => 'Equipamento indisponível';

  @override
  String get planDeviationReasonSafety => 'Segurança';

  @override
  String get swapExercise => 'Trocar exercício';

  @override
  String get revertSwap => 'Desfazer a troca';

  @override
  String proposedExercise(String exercise) {
    return 'Proposto: $exercise';
  }

  @override
  String get planDeviationReasonFeedback => 'Troca no feedback';

  @override
  String get methodologyPlan => 'Plano do treinador';

  @override
  String get planCatalogEmpty => 'Nenhum exercício corresponde à sua busca';

  @override
  String get planCatalogLoadFailed =>
      'Falha ao carregar o catálogo de exercícios';

  @override
  String get planEmptyArea => 'Vazio';

  @override
  String get planMoveUp => 'Mover para cima';

  @override
  String get planMoveDown => 'Mover para baixo';

  @override
  String get planArchivedSuccessfully => 'Plano arquivado';

  @override
  String get planUnarchivedSuccessfully => 'Plano restaurado';

  @override
  String get planImport => 'Importar plano';

  @override
  String get planImportedSuccessfully => 'Plano importado';

  @override
  String get planImportFailed => 'Falha ao importar o plano';

  @override
  String get planShareFailed => 'Falha ao partilhar o plano';
}
