// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_training_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostTrainingRequest _$PostTrainingRequestFromJson(
  Map<String, dynamic> json,
) => PostTrainingRequest(
  duration: (json['duration'] as num).toInt(),
  equipment:
      (json['equipment'] as List<dynamic>?)?.map((e) => e as String).toList() ??
      [],
  gym: json['gym'] as String? ?? '',
  prompt: json['prompt'] as String? ?? '',
  partners:
      (json['partners'] as List<dynamic>?)?.map((e) => e as String).toList() ??
      [],
  skipWarmupCooldown: json['skipWarmupCooldown'] as bool,
  methodology: json['methodology'] as String? ?? '',
  goals:
      (json['goals'] as List<dynamic>?)?.map((e) => e as String).toList() ?? [],
  muscles:
      (json['muscles'] as List<dynamic>?)?.map((e) => e as String).toList() ??
      [],
  type: json['type'] as String? ?? '',
  flags:
      (json['flags'] as List<dynamic>?)?.map((e) => e as String).toList() ?? [],
  disableGymPrompt: json['disableGymPrompt'] as bool,
  disableDefaultPrompt: json['disableDefaultPrompt'] as bool,
  stillSoreMuscles: (json['stillSoreMuscles'] as List<dynamic>?)
      ?.map((e) => e as String)
      .toList(),
);

Map<String, dynamic> _$PostTrainingRequestToJson(
  PostTrainingRequest instance,
) => <String, dynamic>{
  'duration': instance.duration,
  'equipment': instance.equipment,
  'gym': instance.gym,
  'prompt': instance.prompt,
  'partners': instance.partners,
  'skipWarmupCooldown': instance.skipWarmupCooldown,
  'methodology': instance.methodology,
  'goals': instance.goals,
  'muscles': instance.muscles,
  'type': instance.type,
  'flags': instance.flags,
  'disableGymPrompt': instance.disableGymPrompt,
  'disableDefaultPrompt': instance.disableDefaultPrompt,
  'stillSoreMuscles': instance.stillSoreMuscles,
};
