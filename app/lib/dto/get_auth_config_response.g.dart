// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_auth_config_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetAuthConfigResponse _$GetAuthConfigResponseFromJson(
  Map<String, dynamic> json,
) => GetAuthConfigResponse(
  emailAuthEnabled: json['email_auth_enabled'] as bool,
  registrationsEnabled: json['registrations_enabled'] as bool,
);

Map<String, dynamic> _$GetAuthConfigResponseToJson(
  GetAuthConfigResponse instance,
) => <String, dynamic>{
  'email_auth_enabled': instance.emailAuthEnabled,
  'registrations_enabled': instance.registrationsEnabled,
};
