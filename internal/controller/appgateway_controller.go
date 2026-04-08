/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	crdv1beta1 "github.com/crd-isayme-org/api/v1beta1"
)

// AppGatewayReconciler reconciles a AppGateway object
type AppGatewayReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=crd.isayme.org,resources=appgateways,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=crd.isayme.org,resources=appgateways/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=crd.isayme.org,resources=appgateways/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the AppGateway object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.23.1/pkg/reconcile
func (r *AppGatewayReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx)

	var err error

	logger.Info("reconcile start")

	var app = &crdv1beta1.AppGateway{}
	if err := r.Get(ctx, req.NamespacedName, app); err != nil {
		if apierrors.IsNotFound(err) {
			// resource deleted
			// do nothing, related deployment & service will auto deleted
			logger.Info("appgateway deleted")
			return ctrl.Result{}, nil
		}

		logger.Error(err, "get resource failed")
		return ctrl.Result{}, err
	}

	labels := map[string]string{
		"app":  app.Name,
		"uuid": string(app.GetUID()),
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      app.Spec.Deployment.Name,
			Namespace: app.Namespace,
		},
	}

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, deployment, func() error {
		if err := controllerutil.SetControllerReference(app, deployment, r.Scheme); err != nil {
			return err
		}

		containers := []corev1.Container{}
		for _, item := range app.Spec.Deployment.Containers {
			containers = append(containers, corev1.Container{
				Name:  item.Name,
				Image: item.Image,
			})
		}

		deployment.Spec = appsv1.DeploymentSpec{
			Replicas: &app.Spec.Deployment.Replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: labels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					Containers: containers,
				},
			},
		}

		return nil
	})
	if err != nil {
		logger.Error(err, "create or update deployment failed")
		return ctrl.Result{}, err
	}

	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      app.Spec.Service.Name,
			Namespace: app.Namespace,
		},
	}

	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, service, func() error {
		if err := controllerutil.SetControllerReference(app, service, r.Scheme); err != nil {
			return err
		}

		ports := []corev1.ServicePort{}
		for _, port := range app.Spec.Service.Ports {
			ports = append(ports, corev1.ServicePort{
				Name:       port.Name,
				Port:       port.Port,
				TargetPort: intstr.FromInt(int(port.TargetPort)),
			})
		}

		service.Spec = corev1.ServiceSpec{
			Selector: labels,
			Type:     corev1.ServiceTypeClusterIP,
			Ports:    ports,
		}

		return nil
	})
	if err != nil {
		logger.Error(err, "create or update service failed")
		return ctrl.Result{}, err
	}

	if !app.Status.Ready {
		app.Status.Ready = true
		if err := r.Status().Update(ctx, app); err != nil {
			logger.Error(err, "set ready fail")
			return ctrl.Result{}, err
		}
		logger.Info("set ready ok")
	}

	logger.Info("reconcile end")

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *AppGatewayReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&crdv1beta1.AppGateway{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Named("appgateway").
		Complete(r)
}
